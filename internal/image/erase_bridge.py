"""FileForge object erase (inpainting) bridge.

Runs the pinned LaMa fp32 ONNX model inside the shared managed ONNX virtual
environment. The Go engine writes this file into a temporary workspace, starts
one interpreter for a whole job and publishes each validated output atomically.

Every stdout line is a compact JSON event, flushed immediately:

    {"event":"progress","index":0,"total":1}
    {"event":"done","index":0,"output":"/tmp/.../out-0.png","width":640,"height":480,"regions":1}
    {"event":"error","index":1,"message":"..."}

Indices are 0-based positions in the input argument list. A failing image emits
an error event and the batch continues. Fatal start-up problems (missing model,
broken environment, invalid regions) go to stderr and exit non-zero before any
event.

Usage:
    python erase_bridge.py --model <lama.onnx> \
        --format png|jpeg|webp [--quality 1-100] [--threads <n>] \
        --regions-json <json> --out-dir <dir> <input> [<input> ...]

Regions are normalized rectangles {"x":0..1,"y":0..1,"w":0..1,"h":0..1}
relative to the displayed image dimensions (at most 20). V1 regions are
rectangles only; freehand/brush masks are deferred.

Processing strategy:
  * Draw the rectangles into a full-resolution binary mask (PIL ImageDraw),
    dilating each rectangle by DILATE_PIXELS (equivalent to a square MaxFilter
    over the rectangle union, without scanning every full-resolution pixel) so
    object edges are covered; the composite edge is feathered inward with
    GaussianBlur. The dilated mask is the composite mask: every pixel outside
    it keeps its exact original value.
  * Compute the mask bounding box with 64 px of context clamped to the image.
    When that crop fits inside 512x512 the crop is resized to 512x512, run
    through LaMa and resized back; otherwise the whole image is downscaled to
    512x512, run and resized back. The model input is RGB float32 NCHW in
    [0, 1] and a float32 NCHW mask with 1.0 = hole.
  * The pinned model output is RGB float32 in 0..255; values are clipped,
    rounded and converted to uint8.
  * The result is composited only inside the processed mask, with the feather
    ramp applied inward, so pixels outside the mask stay bit-identical. Alpha
    is carried separately and preserved for PNG/WebP; JPEG flattens alpha on
    white.

No new Python dependency is introduced: onnxruntime, numpy and Pillow are the
pinned packages of the shared ONNX environment.
"""

import argparse
import json
import math
import os
import sys

import numpy as np

LAMA_SIZE = 512
CONTEXT_PIXELS = 64
DILATE_PIXELS = 6
FEATHER_RADIUS = 8.0
DEFAULT_QUALITY = 92
MAX_REGIONS = 20
MAX_REGIONS_JSON_BYTES = 4096
BOUNDS_EPSILON = 1e-6


class RegionError(ValueError):
    """Raised when the normalized erase regions are invalid."""


def emit(event, **fields):
    payload = {"event": event}
    payload.update(fields)
    print(json.dumps(payload, separators=(",", ":")), flush=True)


def fail(message):
    print(message, file=sys.stderr, flush=True)
    return 2


def parse_regions(raw):
    """Parses and validates the normalized region rectangles."""
    if not isinstance(raw, str) or not raw.strip():
        raise RegionError("regions are required")
    if len(raw.encode("utf-8")) > MAX_REGIONS_JSON_BYTES:
        raise RegionError(
            "regions JSON exceeds %d bytes" % MAX_REGIONS_JSON_BYTES
        )
    try:
        decoded = json.loads(raw)
    except ValueError as exc:
        raise RegionError("regions must be valid JSON: %s" % exc)
    if not isinstance(decoded, list):
        raise RegionError("regions must be a JSON array")
    if len(decoded) == 0:
        raise RegionError("at least one erase region is required")
    if len(decoded) > MAX_REGIONS:
        raise RegionError(
            "at most %d erase regions are supported" % MAX_REGIONS
        )

    regions = []
    for index, item in enumerate(decoded):
        if not isinstance(item, dict):
            raise RegionError(
                "region %d must be an object with x, y, w and h" % index
            )
        if set(item.keys()) != {"x", "y", "w", "h"}:
            raise RegionError(
                "region %d must contain exactly x, y, w and h" % index
            )
        values = []
        for key in ("x", "y", "w", "h"):
            value = item[key]
            if isinstance(value, bool) or not isinstance(value, (int, float)):
                raise RegionError(
                    "region %d field %s must be a number" % (index, key)
                )
            value = float(value)
            if not math.isfinite(value):
                raise RegionError(
                    "region %d field %s must be finite" % (index, key)
                )
            values.append(value)
        x, y, w, h = values
        if (
            x < 0.0
            or y < 0.0
            or x > 1.0
            or y > 1.0
            or w <= 0.0
            or h <= 0.0
            or w > 1.0
            or h > 1.0
            or x + w > 1.0 + BOUNDS_EPSILON
            or y + h > 1.0 + BOUNDS_EPSILON
        ):
            raise RegionError(
                "region %d must stay inside the image with w > 0 and h > 0"
                % index
            )
        regions.append({"x": x, "y": y, "w": w, "h": h})
    return regions


def region_pixels(regions, width, height):
    """Maps normalized regions to inclusive-exclusive pixel boxes."""
    if width <= 0 or height <= 0:
        raise ValueError("image dimensions must be positive")
    boxes = []
    for region in regions:
        left = int(math.floor(region["x"] * width))
        top = int(math.floor(region["y"] * height))
        right = int(math.ceil((region["x"] + region["w"]) * width))
        bottom = int(math.ceil((region["y"] + region["h"]) * height))
        left = max(0, min(width - 1, left))
        top = max(0, min(height - 1, top))
        right = max(left + 1, min(width, right))
        bottom = max(top + 1, min(height, bottom))
        boxes.append((left, top, right, bottom))
    return boxes


def build_mask_image(regions, width, height):
    """Draws the dilated binary mask on a full-resolution L canvas.

    A square dilation of a union of axis-aligned rectangles is the union of
    each rectangle expanded by the same margin, so expanding the boxes avoids
    scanning the whole image through a MaxFilter kernel.
    """
    from PIL import Image, ImageDraw

    mask = Image.new("L", (width, height), 0)
    draw = ImageDraw.Draw(mask)
    for left, top, right, bottom in region_pixels(regions, width, height):
        left = max(0, left - DILATE_PIXELS)
        top = max(0, top - DILATE_PIXELS)
        right = min(width, right + DILATE_PIXELS)
        bottom = min(height, bottom + DILATE_PIXELS)
        draw.rectangle((left, top, right - 1, bottom - 1), fill=255)
    return mask


def plan_crop(mask_image, width, height, context=CONTEXT_PIXELS, size=LAMA_SIZE):
    """Chooses the 512x512 source crop or the whole-image downscale."""
    bbox = mask_image.getbbox()
    if bbox is None:
        raise ValueError("the erase regions do not cover any pixels")
    left, top, right, bottom = bbox
    crop_left = max(0, left - context)
    crop_top = max(0, top - context)
    crop_right = min(width, right + context)
    crop_bottom = min(height, bottom + context)
    crop_width = crop_right - crop_left
    crop_height = crop_bottom - crop_top
    if crop_width <= size and crop_height <= size:
        return "crop", (crop_left, crop_top, crop_right, crop_bottom)
    return "full", (0, 0, width, height)


def image_tensor(rgb_array):
    """Normalizes a 512x512 RGB uint8/float array to NCHW [0, 1] float32."""
    array = np.asarray(rgb_array, dtype=np.float32)
    if array.ndim != 3 or array.shape[2] != 3:
        raise ValueError("the model image must be HxWx3, got " + str(array.shape))
    if array.shape[0] != LAMA_SIZE or array.shape[1] != LAMA_SIZE:
        raise ValueError(
            "the model image must be %dx%d, got %s"
            % (LAMA_SIZE, LAMA_SIZE, str(array.shape))
        )
    if array.size and (float(array.min()) < 0.0 or float(array.max()) > 255.0):
        raise ValueError("the model image pixels must be in 0..255")
    return np.ascontiguousarray(
        (array / 255.0).transpose(2, 0, 1)[None].astype(np.float32)
    )


def mask_tensor(mask_gray):
    """Normalizes a 512x512 mask (white = hole) to NCHW float [0, 1]."""
    array = np.asarray(mask_gray, dtype=np.float32)
    if array.ndim != 2 or array.shape[0] != LAMA_SIZE or array.shape[1] != LAMA_SIZE:
        raise ValueError(
            "the model mask must be %dx%d, got %s"
            % (LAMA_SIZE, LAMA_SIZE, str(array.shape))
        )
    if array.size and (float(array.min()) < 0.0 or float(array.max()) > 255.0):
        raise ValueError("the model mask values must be in 0..255")
    hole = array >= 128.0
    if not np.any(hole):
        if float(array.max()) <= 0.0:
            raise ValueError("the resized erase mask is empty")
        # A very small region on a heavily downscaled image can average below
        # the threshold; keep its strongest pixel as a one-pixel hole.
        strongest = int(np.argmax(array))
        hole = np.zeros(array.shape, dtype=bool)
        hole.reshape(-1)[strongest] = True
    return np.ascontiguousarray(hole.astype(np.float32)[None, None, :, :])


def decode_output(raw_output):
    """Validates LaMa's RGB float 0..255 output and returns uint8 HxWx3."""
    output = np.asarray(raw_output, dtype=np.float32)
    if output.ndim == 4:
        if output.shape[0] != 1:
            raise ValueError(
                "unexpected inpainting batch size: " + str(output.shape)
            )
        output = output[0]
    if output.ndim != 3:
        raise ValueError(
            "unexpected inpainting output shape: " + str(output.shape)
        )
    if output.shape == (3, LAMA_SIZE, LAMA_SIZE):
        output = output.transpose(1, 2, 0)
    elif output.shape != (LAMA_SIZE, LAMA_SIZE, 3):
        raise ValueError(
            "unexpected inpainting output shape: " + str(output.shape)
        )
    if output.size and not np.all(np.isfinite(output)):
        raise ValueError("the inpainting model returned non-finite values")
    # The pinned export returns 0..255 floats (not 0..1): clip and round.
    return np.clip(output, 0.0, 255.0).round().astype(np.uint8)


def load_session(model_path, threads):
    """Loads LaMa and validates its named inputs and fixed 512 shape."""
    import onnxruntime as ort

    if not os.path.isfile(model_path) or os.path.getsize(model_path) == 0:
        raise RuntimeError(
            "the object erase model file is missing or empty: " + model_path
        )

    options = ort.SessionOptions()
    if threads > 0:
        options.intra_op_num_threads = threads
    session = ort.InferenceSession(
        model_path,
        sess_options=options,
        providers=["CPUExecutionProvider"],
    )

    inputs = {item.name: item for item in session.get_inputs()}
    for name, channels in (("image", 3), ("mask", 1)):
        if name not in inputs:
            raise RuntimeError(
                "the inpainting model must expose an input named %s" % name
            )
        shape = list(inputs[name].shape)
        if len(shape) != 4:
            raise RuntimeError(
                "the inpainting model input %s must be NCHW, got %s"
                % (name, str(shape))
            )
        if isinstance(shape[0], int) and shape[0] != 1:
            raise RuntimeError(
                "the inpainting model input %s expects batch %d, want 1"
                % (name, shape[0])
            )
        if isinstance(shape[1], int) and shape[1] != channels:
            raise RuntimeError(
                "the inpainting model input %s expects %d channels, got %d"
                % (name, channels, shape[1])
            )
        for axis, axis_name in ((2, "height"), (3, "width")):
            value = shape[axis]
            if isinstance(value, int) and value > 0 and value != LAMA_SIZE:
                raise RuntimeError(
                    "the inpainting model input %s expects a %d px %s, want %d"
                    % (name, value, axis_name, LAMA_SIZE)
                )

    outputs = session.get_outputs()
    if not outputs:
        raise RuntimeError("the inpainting model exposes no outputs")

    return session, "image", "mask", outputs[0].name


def run_inpaint(session, image_name, mask_name, output_name, rgb_array, mask_array):
    """Runs one 512x512 inpainting pass and returns uint8 RGB."""
    image_input = image_tensor(rgb_array)
    mask_input = mask_tensor(mask_array)
    outputs = session.run(
        [output_name],
        {image_name: image_input, mask_name: mask_input},
    )
    if not outputs:
        raise RuntimeError("the inpainting model returned no output")
    return decode_output(outputs[0])


def composite_into(pixels, generated, mask_box, origin_x, origin_y):
    """Composites generated RGB onto pixels only where mask_box is white.

    The mask is dilated when built; the alpha ramp is computed inward with a
    smoothstep over the blurred mask so the mask boundary blends from the
    generated fill back to the original, while every pixel outside the mask
    keeps its exact original value. Rows are processed in bounded bands so the
    temporary float buffers stay small even on 64 MP images.
    """
    from PIL import ImageChops, ImageFilter

    width, height = mask_box.size
    if generated.shape[:2] != (height, width) or generated.shape[2] != 3:
        raise ValueError(
            "generated patch shape %s does not match mask %dx%d"
            % (str(generated.shape), width, height)
        )

    if FEATHER_RADIUS > 0.0:
        blurred = mask_box.filter(ImageFilter.GaussianBlur(radius=FEATHER_RADIUS))
        product = ImageChops.multiply(mask_box, blurred)
        peak = product.getextrema()[1]
        del product
    else:
        blurred = None
        peak = 0

    band_height = max(1, min(512, (1 << 20) // max(1, width)))
    for top in range(0, height, band_height):
        bottom = min(height, top + band_height)
        box = (0, top, width, bottom)
        binary = np.asarray(mask_box.crop(box)) > 0
        if peak > 0:
            blurred_band = (
                np.asarray(blurred.crop(box), dtype=np.float32) / float(peak)
            )
            ramp = np.clip((blurred_band - 0.5) / 0.5, 0.0, 1.0)
            ramp = ramp * ramp * (3.0 - 2.0 * ramp)
            alpha = (ramp * binary).astype(np.float32)
        else:
            alpha = binary.astype(np.float32)
        if not np.any(alpha > 0.0):
            continue

        weight = alpha[:, :, None]
        y0 = origin_y + top
        y1 = origin_y + bottom
        x0 = origin_x
        x1 = origin_x + width
        region = pixels[y0:y1, x0:x1].astype(np.float32)
        patch = generated[top:bottom].astype(np.float32)
        blended = region * (1.0 - weight) + patch * weight
        pixels[y0:y1, x0:x1] = (
            np.clip(blended, 0.0, 255.0).round().astype(np.uint8)
        )


def save_image(image, path, format_name, quality):
    """Saves PNG/JPEG/WebP with sane quality and alpha handling."""
    from PIL import Image

    if format_name == "jpeg":
        if image.mode == "RGBA":
            background = Image.new("RGB", image.size, (255, 255, 255))
            background.paste(image, mask=image.getchannel("A"))
            image = background
        elif image.mode != "RGB":
            image = image.convert("RGB")
        image.save(path, format="JPEG", quality=quality, subsampling=0, optimize=True)
        return
    if format_name == "webp":
        image.save(path, format="WEBP", quality=quality, method=4)
        return

    image.save(path, format="PNG", optimize=True)


def erase_image(
    session,
    image_name,
    mask_name,
    output_name,
    source_path,
    output_path,
    regions,
    format_name,
    quality,
):
    """Erases the normalized regions of one image and saves the result."""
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

    height, width = pixels.shape[:2]
    mask_image = build_mask_image(regions, width, height)
    _, box = plan_crop(mask_image, width, height)
    box_width = box[2] - box[0]
    box_height = box[3] - box[1]
    if box_width <= 0 or box_height <= 0:
        raise ValueError("the erase crop is empty")

    source_image = Image.fromarray(pixels, mode="RGB")
    crop_image = source_image.crop(box)
    mask_box = mask_image.crop(box)
    if (box_width, box_height) != (LAMA_SIZE, LAMA_SIZE):
        model_image = crop_image.resize(
            (LAMA_SIZE, LAMA_SIZE), Image.Resampling.BICUBIC
        )
        model_mask_image = mask_box.resize(
            (LAMA_SIZE, LAMA_SIZE), Image.Resampling.BILINEAR
        )
    else:
        model_image = crop_image
        model_mask_image = mask_box

    generated_512 = run_inpaint(
        session,
        image_name,
        mask_name,
        output_name,
        np.asarray(model_image, dtype=np.uint8),
        np.asarray(model_mask_image, dtype=np.uint8),
    )
    generated_image = Image.fromarray(generated_512, mode="RGB")
    if (box_width, box_height) != (LAMA_SIZE, LAMA_SIZE):
        generated_image = generated_image.resize(
            (box_width, box_height), Image.Resampling.LANCZOS
        )
    generated = np.asarray(generated_image, dtype=np.uint8)
    composite_into(pixels, generated, mask_box, box[0], box[1])

    result = Image.fromarray(pixels, mode="RGB")
    if alpha is not None and format_name != "jpeg":
        result = result.convert("RGBA")
        result.putalpha(Image.fromarray(alpha, mode="L"))

    save_image(result, output_path, format_name, quality)
    return width, height, len(regions)


def main():
    parser = argparse.ArgumentParser(
        description="Erase objects from photos locally with the LaMa ONNX model."
    )
    parser.add_argument("--model", required=True)
    parser.add_argument("--format", default="png", choices=("png", "jpeg", "webp"))
    parser.add_argument("--quality", type=int, default=DEFAULT_QUALITY)
    parser.add_argument("--threads", type=int, default=0)
    parser.add_argument("--regions-json", required=True)
    parser.add_argument("--out-dir", required=True)
    parser.add_argument("inputs", nargs="+")
    args = parser.parse_args()

    if args.quality < 1 or args.quality > 100:
        return fail("quality must be between 1 and 100")
    try:
        regions = parse_regions(args.regions_json)
    except RegionError as exc:
        return fail(str(exc))

    try:
        from PIL import Image, ImageOps  # noqa: F401 - fail early if Pillow is broken

        session, image_name, mask_name, output_name = load_session(
            args.model, args.threads
        )
        os.makedirs(args.out_dir, exist_ok=True)
    except Exception as exc:  # pragma: no cover - reported through stderr
        return fail(str(exc) or exc.__class__.__name__)

    total = len(args.inputs)
    for index, source in enumerate(args.inputs):
        try:
            extension = "jpg" if args.format == "jpeg" else args.format
            output = os.path.join(args.out_dir, "out-%d.%s" % (index, extension))
            width, height, region_count = erase_image(
                session,
                image_name,
                mask_name,
                output_name,
                source,
                output,
                regions,
                args.format,
                args.quality,
            )
            emit(
                "done",
                index=index,
                output=output,
                width=width,
                height=height,
                regions=region_count,
            )
        except Exception as exc:
            emit("error", index=index, message=str(exc) or exc.__class__.__name__)
        finally:
            emit("progress", index=index, total=total)

    return 0


if __name__ == "__main__":
    sys.exit(main())
