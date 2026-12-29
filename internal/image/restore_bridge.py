"""FileForge face restoration bridge.

Runs the pinned YuNet face detector and RestoreFormer++ ONNX model inside the
shared managed ONNX virtual environment. The Go engine writes this file into a
temporary workspace, starts one interpreter for a whole chunk and publishes
each validated output atomically.

Every stdout line is a compact JSON event, flushed immediately:

    {"event":"progress","index":0,"total":2}
    {"event":"done","index":0,"output":"/tmp/.../out-0.png","width":640,"height":480,"faces":1}
    {"event":"error","index":1,"message":"..."}

Indices are 0-based positions in the input argument list. A failing image emits
an error event and the batch continues. Fatal start-up problems (missing model,
broken environment) go to stderr and exit non-zero before any event.

Usage:
    python restore_bridge.py --detector-model <yunet.onnx> \
        --restore-model <restoreformer.onnx> --blend 0-100 \
        --format png|jpeg|webp [--quality 1-100] [--threads <n>] \
        --out-dir <dir> <input> [<input> ...]

No new Python dependency is introduced: onnxruntime, numpy and Pillow are the
pinned packages of the shared ONNX environment. The 5-point alignment uses a
closed-form similarity transform solved with numpy least squares; the feathered
mask is built with numpy and Pillow, so no OpenCV, scipy or scikit-image import
is required at runtime.
"""

import argparse
import json
import math
import os
import sys

import numpy as np

STRIDES = (8, 16, 32)
PAD = 32
DETECT_MAX = 1280
FACE_SCORE_THRESHOLD = 0.6
MIN_FACE_SIZE = 32
MAX_FACES = 10
NMS_IOU_THRESHOLD = 0.3
MAX_ROWS_PER_STRIDE = 6000

RESTORE_SIZE = 512
FEATHER_PIXELS = 64
DEFAULT_QUALITY = 92

# FFHQ-512 five-point template (eyes, nose, mouth corners), matching the crop
# RestoreFormer++ was trained on.
FFHQ_512_TEMPLATE = np.array(
    [
        (192.98, 239.95),
        (318.90, 240.19),
        (256.63, 314.02),
        (201.26, 371.41),
        (313.09, 371.15),
    ],
    dtype=np.float64,
)


class LandmarkUnavailable(RuntimeError):
    """Raised when the detector does not expose usable 5-point landmarks."""


def emit(event, **fields):
    payload = {"event": event}
    payload.update(fields)
    print(json.dumps(payload, separators=(",", ":")), flush=True)


def fail(message):
    print(message, file=sys.stderr, flush=True)
    return 2


def load_sessions(detector_path, restore_path, threads):
    import onnxruntime as ort

    for label, path in (
        ("face detector", detector_path),
        ("face restoration model", restore_path),
    ):
        if not os.path.isfile(path) or os.path.getsize(path) == 0:
            raise RuntimeError(
                "the %s file is missing or empty: %s" % (label, path)
            )

    options = ort.SessionOptions()
    if threads > 0:
        options.intra_op_num_threads = threads

    detector = ort.InferenceSession(
        detector_path,
        sess_options=options,
        providers=["CPUExecutionProvider"],
    )
    detector_inputs = detector.get_inputs()
    if len(detector_inputs) != 1:
        raise RuntimeError("the face detector must expose exactly one input")

    restore = ort.InferenceSession(
        restore_path,
        sess_options=options,
        providers=["CPUExecutionProvider"],
    )
    restore_inputs = restore.get_inputs()
    if len(restore_inputs) != 1:
        raise RuntimeError("the restoration model must expose exactly one input")

    restore_shape = list(restore_inputs[0].shape)
    if len(restore_shape) != 4:
        raise RuntimeError(
            "the restoration model input must be NCHW, got " + str(restore_shape)
        )
    fixed_height = restore_shape[2] if isinstance(restore_shape[2], int) else 0
    fixed_width = restore_shape[3] if isinstance(restore_shape[3], int) else 0
    if fixed_height and fixed_height != RESTORE_SIZE:
        raise RuntimeError(
            "the restoration model expects a %d px input height, want %d"
            % (fixed_height, RESTORE_SIZE)
        )
    if fixed_width and fixed_width != RESTORE_SIZE:
        raise RuntimeError(
            "the restoration model expects a %d px input width, want %d"
            % (fixed_width, RESTORE_SIZE)
        )

    restore_outputs = restore.get_outputs()
    if not restore_outputs:
        raise RuntimeError("the restoration model exposes no outputs")

    return (
        detector,
        detector_inputs[0].name,
        restore,
        restore_inputs[0].name,
        restore_outputs[0].name,
    )


def _as_channel_matrix(raw, columns, label, stride):
    array = np.asarray(raw, dtype=np.float32)
    if array.ndim == 3:
        if array.shape[0] != 1:
            raise RuntimeError(
                "unexpected %s_%d batch dimension: %s"
                % (label, stride, str(array.shape))
            )
        array = array[0]
    elif array.ndim != 2:
        raise RuntimeError(
            "unexpected %s_%d shape: %s" % (label, stride, str(array.shape))
        )
    if array.shape[1] != columns:
        raise RuntimeError(
            "unexpected %s_%d shape: %s" % (label, stride, str(array.shape))
        )
    return array


def _box_iou(left, right):
    left_x = max(left[0], right[0])
    left_y = max(left[1], right[1])
    right_x = min(left[0] + left[2], right[0] + right[2])
    right_y = min(left[1] + left[3], right[1] + right[3])
    width = max(0.0, right_x - left_x)
    height = max(0.0, right_y - left_y)
    intersection = width * height
    if intersection <= 0:
        return 0.0
    union = left[2] * left[3] + right[2] * right[3] - intersection
    if union <= 0:
        return 0.0
    return intersection / union


def detect_faces(detector, input_name, rgb, detect_max=DETECT_MAX):
    """Returns detected faces in source pixels with decoded 5-point landmarks."""
    from PIL import Image

    source_height, source_width = rgb.shape[:2]
    longest = max(source_width, source_height)
    scale = 1.0
    if longest > detect_max:
        scale = float(detect_max) / float(longest)

    content_width = max(1, int(round(source_width * scale)))
    content_height = max(1, int(round(source_height * scale)))
    if (content_width, content_height) != (source_width, source_height):
        resized = Image.fromarray(rgb).resize(
            (content_width, content_height), Image.Resampling.BILINEAR
        )
        working = np.array(resized, dtype=np.uint8)
    else:
        working = rgb

    input_width = (content_width + PAD - 1) // PAD * PAD
    input_height = (content_height + PAD - 1) // PAD * PAD
    canvas = np.zeros((input_height, input_width, 3), dtype=np.uint8)
    canvas[:content_height, :content_width] = working

    # YuNet takes raw BGR floats in 0-255, NCHW, no normalisation.
    tensor = np.ascontiguousarray(
        canvas[:, :, ::-1].transpose(2, 0, 1)[None].astype(np.float32)
    )
    outputs = detector.run(None, {input_name: tensor})
    names = [output.name for output in detector.get_outputs()]
    data = dict(zip(names, outputs))

    face_rows = []
    for stride in STRIDES:
        for label in ("cls", "obj", "bbox", "kps"):
            name = "%s_%d" % (label, stride)
            if name not in data:
                if label == "kps":
                    raise LandmarkUnavailable(
                        "the face detector does not expose 5-point landmarks (%s)"
                        % name
                    )
                raise RuntimeError("the face detector output %s is missing" % name)

        cls = _as_channel_matrix(data["cls_%d" % stride], 1, "cls", stride)[:, 0]
        obj = _as_channel_matrix(data["obj_%d" % stride], 1, "obj", stride)[:, 0]
        bbox = _as_channel_matrix(data["bbox_%d" % stride], 4, "bbox", stride)
        kps = _as_channel_matrix(data["kps_%d" % stride], 10, "kps", stride)
        if not (len(cls) == len(obj) == len(bbox) == len(kps)):
            raise RuntimeError(
                "the face detector produced mismatched anchor counts at stride %d"
                % stride
            )

        score = np.sqrt(np.clip(cls, 0.0, 1.0) * np.clip(obj, 0.0, 1.0))
        indexes = np.where(score >= FACE_SCORE_THRESHOLD)[0]
        if indexes.size == 0:
            continue
        if indexes.size > MAX_ROWS_PER_STRIDE:
            order = np.argsort(-score[indexes])[:MAX_ROWS_PER_STRIDE]
            indexes = indexes[order]

        columns = input_width // stride
        rows = indexes // columns
        cols = indexes % columns
        selected_bbox = bbox[indexes]
        widths = np.exp(selected_bbox[:, 2]) * stride
        heights = np.exp(selected_bbox[:, 3]) * stride
        centres_x = (cols + selected_bbox[:, 0]) * stride
        centres_y = (rows + selected_bbox[:, 1]) * stride

        scale_x = source_width / float(content_width)
        scale_y = source_height / float(content_height)

        selected_kps = kps[indexes]
        landmarks = np.empty((len(indexes), 5, 2), dtype=np.float64)
        for point in range(5):
            landmarks[:, point, 0] = (
                selected_kps[:, point * 2] + cols
            ) * stride * scale_x
            landmarks[:, point, 1] = (
                selected_kps[:, point * 2 + 1] + rows
            ) * stride * scale_y

        for position in range(len(indexes)):
            width = float(widths[position] * scale_x)
            height = float(heights[position] * scale_y)
            if not math.isfinite(width) or not math.isfinite(height):
                continue
            if width < MIN_FACE_SIZE or height < MIN_FACE_SIZE:
                continue
            x = float((centres_x[position] - widths[position] / 2.0) * scale_x)
            y = float((centres_y[position] - heights[position] / 2.0) * scale_y)
            points = landmarks[position]
            if not np.all(np.isfinite(points)):
                continue
            face_rows.append(
                {
                    "x": x,
                    "y": y,
                    "w": width,
                    "h": height,
                    "score": float(score[indexes[position]]),
                    "landmarks": [(float(px), float(py)) for px, py in points],
                }
            )

    face_rows.sort(key=lambda face: face["score"], reverse=True)
    kept = []
    for face in face_rows:
        box = (face["x"], face["y"], face["w"], face["h"])
        if any(
            _box_iou(box, (other["x"], other["y"], other["w"], other["h"]))
            > NMS_IOU_THRESHOLD
            for other in kept
        ):
            continue
        kept.append(face)
        if len(kept) >= MAX_FACES:
            break

    return kept


def compute_similarity(source_points, destination_points):
    """Solves the similarity transform mapping source points to destination ones.

    Returns (a, b, tx, ty) for:
        u = a * x - b * y + tx
        v = b * x + a * y + ty
    solved with numpy least squares over the five point pairs.
    """
    source = np.asarray(source_points, dtype=np.float64)
    destination = np.asarray(destination_points, dtype=np.float64)
    if source.shape != destination.shape or source.ndim != 2 or source.shape[1] != 2:
        raise RuntimeError("alignment points must be N x 2")

    count = source.shape[0]
    matrix = np.zeros((count * 2, 4), dtype=np.float64)
    rhs = np.zeros(count * 2, dtype=np.float64)
    for index in range(count):
        x, y = source[index]
        u, v = destination[index]
        matrix[index * 2] = [x, -y, 1.0, 0.0]
        rhs[index * 2] = u
        matrix[index * 2 + 1] = [y, x, 0.0, 1.0]
        rhs[index * 2 + 1] = v

    solution, _, _, _ = np.linalg.lstsq(matrix, rhs, rcond=None)
    a, b, tx, ty = (float(value) for value in solution)
    if not all(math.isfinite(value) for value in (a, b, tx, ty)):
        raise RuntimeError("the face alignment transform is not finite")
    if a * a + b * b < 1e-8:
        raise RuntimeError("the face landmarks are degenerate")
    return a, b, tx, ty


def align_face(rgb_image, landmarks):
    """Crops a 512x512 FFHQ-aligned RGB image and returns it with the transform."""
    from PIL import Image

    a, b, tx, ty = compute_similarity(landmarks, FFHQ_512_TEMPLATE)
    denominator = a * a + b * b
    # PIL maps output (crop) pixels back to input (source) pixels.
    inverse = (
        a / denominator,
        b / denominator,
        -(a * tx + b * ty) / denominator,
        -b / denominator,
        a / denominator,
        (b * tx - a * ty) / denominator,
    )
    aligned = rgb_image.transform(
        (RESTORE_SIZE, RESTORE_SIZE),
        Image.Transform.AFFINE,
        inverse,
        resample=Image.Resampling.BICUBIC,
        fillcolor=(0, 0, 0),
    )
    return aligned, (a, b, tx, ty)


def restore_crop(session, input_name, output_name, aligned_image):
    from PIL import Image

    pixels = np.asarray(aligned_image, dtype=np.float32)
    if pixels.shape[:2] != (RESTORE_SIZE, RESTORE_SIZE) or pixels.shape[2] != 3:
        raise RuntimeError(
            "unexpected aligned crop shape: " + str(pixels.shape)
        )
    tensor = np.ascontiguousarray(
        ((pixels / 127.5) - 1.0).transpose(2, 0, 1)[None]
    )
    outputs = session.run([output_name], {input_name: tensor})
    if not outputs:
        raise RuntimeError("the restoration model returned no output")

    output = np.asarray(outputs[0], dtype=np.float32)
    if output.ndim == 4:
        if output.shape[0] != 1:
            raise RuntimeError(
                "unexpected restoration batch size: " + str(output.shape)
            )
        output = output[0]
    if output.ndim != 3:
        raise RuntimeError(
            "unexpected restoration output shape: " + str(output.shape)
        )
    if output.shape[0] == 3:
        output = output.transpose(1, 2, 0)
    elif output.shape[2] != 3:
        raise RuntimeError(
            "unexpected restoration output channels: " + str(output.shape)
        )
    if output.shape[0] != RESTORE_SIZE or output.shape[1] != RESTORE_SIZE:
        raise RuntimeError(
            "unexpected restoration output size: " + str(output.shape)
        )

    # The pinned model output is unclipped [-1, 1].
    clipped = np.clip(output, -1.0, 1.0)
    restored = np.clip((clipped + 1.0) * 127.5, 0.0, 255.0).round().astype(np.uint8)
    return Image.fromarray(restored, mode="RGB")


def feather_mask(size=RESTORE_SIZE, feather=FEATHER_PIXELS):
    """Builds a smooth border-feathered mask in the aligned crop space."""
    coordinates = np.arange(size, dtype=np.float32)
    distance = np.minimum(coordinates, size - 1 - coordinates)
    ramp = np.clip(distance / float(feather), 0.0, 1.0)
    ramp = ramp * ramp * (3.0 - 2.0 * ramp)
    return (ramp[:, None] * ramp[None, :]).astype(np.float32)


def composite_face(working_rgb, restored_crop_image, transform, blend_percent):
    """Warps one restored crop back and blends it with a feathered mask."""
    from PIL import Image

    a, b, tx, ty = transform
    height, width = working_rgb.shape[:2]
    forward = (a, -b, tx, b, a, ty)
    layer = restored_crop_image.transform(
        (width, height),
        Image.Transform.AFFINE,
        forward,
        resample=Image.Resampling.BICUBIC,
        fillcolor=(0, 0, 0),
    )
    mask_image = Image.fromarray(
        np.clip(feather_mask() * 255.0, 0.0, 255.0).astype(np.uint8), mode="L"
    ).transform(
        (width, height),
        Image.Transform.AFFINE,
        forward,
        resample=Image.Resampling.BILINEAR,
        fillcolor=0,
    )
    alpha = (
        np.asarray(mask_image, dtype=np.float32) / 255.0 * (blend_percent / 100.0)
    )[:, :, None]
    original = working_rgb.astype(np.float32)
    restored = np.asarray(layer, dtype=np.float32)
    blended = original * (1.0 - alpha) + restored * alpha
    return np.clip(blended, 0.0, 255.0).round().astype(np.uint8)


def save_image(image, path, format_name, quality):
    from PIL import Image

    if format_name == "jpeg":
        if image.mode == "RGBA":
            background = Image.new("RGB", image.size, (255, 255, 255))
            background.paste(image, mask=image.getchannel("A"))
            image = background
        elif image.mode != "RGB":
            image = image.convert("RGB")
        image.save(
            path, format="JPEG", quality=quality, subsampling=0, optimize=True
        )
        return
    if format_name == "webp":
        image.save(path, format="WEBP", quality=quality, method=4)
        return

    image.save(path, format="PNG", optimize=True)


def restore_image(
    detector,
    detector_input,
    restore_session,
    restore_input,
    restore_output,
    source_path,
    output_path,
    blend_percent,
    format_name,
    quality,
):
    from PIL import Image, ImageOps

    with Image.open(source_path) as opened:
        oriented = ImageOps.exif_transpose(opened)
        has_alpha = oriented.mode in ("RGBA", "LA") or (
            oriented.mode == "P" and "transparency" in oriented.info
        )
        alpha = None
        if has_alpha and format_name == "jpeg":
            rgba = oriented.convert("RGBA")
            flat = Image.new("RGB", rgba.size, (255, 255, 255))
            flat.paste(rgba, mask=rgba.getchannel("A"))
            pixels = np.array(flat, dtype=np.uint8)
        elif has_alpha:
            rgba = oriented.convert("RGBA")
            alpha = np.array(rgba.getchannel("A"), dtype=np.uint8)
            pixels = np.array(rgba.convert("RGB"), dtype=np.uint8)
        else:
            pixels = np.array(oriented.convert("RGB"), dtype=np.uint8)

    faces = detect_faces(detector, detector_input, pixels)
    working = pixels.copy()
    restored_faces = 0
    source_image = Image.fromarray(pixels)
    for face in faces:
        aligned, transform = align_face(source_image, face["landmarks"])
        restored = restore_crop(
            restore_session, restore_input, restore_output, aligned
        )
        working = composite_face(working, restored, transform, blend_percent)
        restored_faces += 1

    result = Image.fromarray(working, mode="RGB")
    if alpha is not None and format_name != "jpeg":
        result = result.convert("RGBA")
        result.putalpha(Image.fromarray(alpha, mode="L"))

    save_image(result, output_path, format_name, quality)
    return result.size[0], result.size[1], restored_faces


def main():
    parser = argparse.ArgumentParser(
        description="Restore faces in photos locally with managed ONNX models."
    )
    parser.add_argument("--detector-model", required=True)
    parser.add_argument("--restore-model", required=True)
    parser.add_argument("--blend", type=int, default=70)
    parser.add_argument("--format", default="png", choices=("png", "jpeg", "webp"))
    parser.add_argument("--quality", type=int, default=DEFAULT_QUALITY)
    parser.add_argument("--threads", type=int, default=0)
    parser.add_argument("--out-dir", required=True)
    parser.add_argument("inputs", nargs="+")
    args = parser.parse_args()

    if args.blend < 0 or args.blend > 100:
        return fail("blend must be between 0 and 100")
    if args.quality < 1 or args.quality > 100:
        return fail("quality must be between 1 and 100")

    try:
        from PIL import Image  # noqa: F401 - fail early when Pillow is broken

        (
            detector,
            detector_input,
            restore_session,
            restore_input,
            restore_output,
        ) = load_sessions(args.detector_model, args.restore_model, args.threads)
        os.makedirs(args.out_dir, exist_ok=True)
    except Exception as exc:  # pragma: no cover - reported through stderr
        return fail(str(exc) or exc.__class__.__name__)

    total = len(args.inputs)
    for index, source in enumerate(args.inputs):
        try:
            extension = "jpg" if args.format == "jpeg" else args.format
            output = os.path.join(args.out_dir, "out-%d.%s" % (index, extension))
            width, height, faces = restore_image(
                detector,
                detector_input,
                restore_session,
                restore_input,
                restore_output,
                source,
                output,
                args.blend,
                args.format,
                args.quality,
            )
            emit(
                "done",
                index=index,
                output=output,
                width=width,
                height=height,
                faces=faces,
            )
        except Exception as exc:
            emit("error", index=index, message=str(exc) or exc.__class__.__name__)
        finally:
            emit("progress", index=index, total=total)

    return 0


if __name__ == "__main__":
    sys.exit(main())
