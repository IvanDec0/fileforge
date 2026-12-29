"""Pure-helper tests for erase_bridge.py (no ONNX model required)."""

import json
import os
import tempfile
import unittest

import numpy as np
from PIL import Image, ImageDraw

import erase_bridge


class FakeInpaintSession:
    """A deterministic stand-in for the LaMa session; enforces the feed contract."""

    def __init__(self):
        self.feeds = None
        self.calls = 0

    def run(self, outputs, feeds):
        self.calls += 1
        image = feeds["image"]
        mask = feeds["mask"]
        if image.shape != (1, 3, 512, 512) or image.dtype != np.float32:
            raise AssertionError("unexpected image feed: %s %s" % (image.shape, image.dtype))
        if mask.shape != (1, 1, 512, 512) or mask.dtype != np.float32:
            raise AssertionError("unexpected mask feed: %s %s" % (mask.shape, mask.dtype))
        self.feeds = {"image": image, "mask": mask}
        rgb = image[0].transpose(1, 2, 0) * 255.0
        hole = mask[0, 0][:, :, None] > 0.5
        fill = np.array([240.0, 20.0, 30.0], dtype=np.float32)
        out = np.where(hole, fill, rgb)
        return [out.transpose(2, 0, 1)[None].astype(np.float32)]


class ParseRegionsTests(unittest.TestCase):
    def test_accepts_valid_regions_and_normalizes_numbers(self):
        regions = erase_bridge.parse_regions(
            json.dumps(
                [
                    {"x": 0, "y": 0.25, "w": 1, "h": 0.5},
                    {"x": 0.1, "y": 0.1, "w": 0.2, "h": 0.3},
                ]
            )
        )
        self.assertEqual(len(regions), 2)
        self.assertEqual(regions[0], {"x": 0.0, "y": 0.25, "w": 1.0, "h": 0.5})
        self.assertEqual(regions[1]["w"], 0.2)

    def test_rejects_invalid_payloads(self):
        cases = [
            "",
            "not json",
            "{}",
            "[]",
            json.dumps([{"x": 0, "y": 0, "w": 1, "h": 1, "z": 2}]),
            json.dumps([{"x": 0, "y": 0, "w": 0, "h": 1}]),
            json.dumps([{"x": 0.8, "y": 0, "w": 0.3, "h": 1}]),
            json.dumps([{"x": -0.1, "y": 0, "w": 0.2, "h": 0.2}]),
            json.dumps([{"x": 0, "y": 0, "w": True, "h": 1}]),
            json.dumps([{"x": 0, "y": 0, "w": 1, "h": 1}] * 21),
        ]
        for raw in cases:
            with self.subTest(raw=raw[:40]):
                with self.assertRaises(erase_bridge.RegionError):
                    erase_bridge.parse_regions(raw)

    def test_region_pixels_maps_and_clamps(self):
        boxes = erase_bridge.region_pixels(
            [{"x": 0.25, "y": 0.5, "w": 0.5, "h": 0.5}], 400, 200
        )
        self.assertEqual(boxes, [(100, 100, 300, 200)])

        tiny = erase_bridge.region_pixels(
            [{"x": 0.999, "y": 0.999, "w": 0.001, "h": 0.001}], 10, 10
        )
        self.assertEqual(tiny, [(9, 9, 10, 10)])


class MaskAndCropTests(unittest.TestCase):
    def test_mask_is_drawn_and_dilated(self):
        regions = [{"x": 0.25, "y": 0.25, "w": 0.25, "h": 0.25}]
        mask = erase_bridge.build_mask_image(regions, 200, 200)
        self.assertEqual(mask.mode, "L")
        self.assertEqual(mask.size, (200, 200))
        self.assertEqual(mask.getpixel((0, 0)), 0)
        self.assertEqual(mask.getpixel((100, 100)), 255)
        # The 50 px rectangle spans 50..100 and is dilated by 6 px.
        self.assertEqual(mask.getpixel((45, 50)), 255)
        self.assertEqual(mask.getpixel((43, 50)), 0)

    def test_crop_strategy_uses_context_clamped_to_image(self):
        mask = Image.new("L", (1200, 800), 0)
        ImageDraw.Draw(mask).rectangle((500, 300, 600, 400), fill=255)
        mode, box = erase_bridge.plan_crop(mask, 1200, 800)
        self.assertEqual(mode, "crop")
        self.assertEqual(box, (436, 236, 665, 465))

        edge_mask = Image.new("L", (1200, 800), 0)
        ImageDraw.Draw(edge_mask).rectangle((0, 0, 40, 40), fill=255)
        mode, box = erase_bridge.plan_crop(edge_mask, 1200, 800)
        self.assertEqual(mode, "crop")
        self.assertEqual(box, (0, 0, 105, 105))

    def test_crop_strategy_falls_back_to_full_image_when_too_large(self):
        mask = Image.new("L", (2000, 1000), 0)
        ImageDraw.Draw(mask).rectangle((100, 100, 1800, 900), fill=255)
        mode, box = erase_bridge.plan_crop(mask, 2000, 1000)
        self.assertEqual(mode, "full")
        self.assertEqual(box, (0, 0, 2000, 1000))

    def test_empty_mask_fails_crop_plan(self):
        mask = Image.new("L", (64, 64), 0)
        with self.assertRaises(ValueError):
            erase_bridge.plan_crop(mask, 64, 64)


class TensorTests(unittest.TestCase):
    def test_image_tensor_normalizes_to_nchw(self):
        pixels = np.zeros((512, 512, 3), dtype=np.uint8)
        pixels[:, :, 0] = 255
        pixels[:, :, 1] = 128
        tensor = erase_bridge.image_tensor(pixels)
        self.assertEqual(tensor.shape, (1, 3, 512, 512))
        self.assertEqual(tensor.dtype, np.float32)
        self.assertAlmostEqual(float(tensor[0, 0, 0, 0]), 1.0)
        self.assertAlmostEqual(float(tensor[0, 1, 0, 0]), 128.0 / 255.0, places=5)
        self.assertAlmostEqual(float(tensor[0, 2, 0, 0]), 0.0)

    def test_image_tensor_rejects_wrong_shape_or_range(self):
        with self.assertRaises(ValueError):
            erase_bridge.image_tensor(np.zeros((64, 64, 3), dtype=np.uint8))
        with self.assertRaises(ValueError):
            erase_bridge.image_tensor(np.full((512, 512, 3), 300, dtype=np.float32))

    def test_mask_tensor_marks_holes_as_one(self):
        mask = np.zeros((512, 512), dtype=np.uint8)
        mask[100:120, 100:120] = 255
        tensor = erase_bridge.mask_tensor(mask)
        self.assertEqual(tensor.shape, (1, 1, 512, 512))
        self.assertEqual(tensor.dtype, np.float32)
        self.assertEqual(float(tensor[0, 0, 110, 110]), 1.0)
        self.assertEqual(float(tensor[0, 0, 0, 0]), 0.0)

    def test_mask_tensor_requires_nonempty_mask(self):
        with self.assertRaises(ValueError):
            erase_bridge.mask_tensor(np.zeros((512, 512), dtype=np.uint8))
        with self.assertRaises(ValueError):
            erase_bridge.mask_tensor(np.zeros((16, 16), dtype=np.uint8))


class OutputTests(unittest.TestCase):
    def test_decode_output_handles_nchw_and_clamps(self):
        raw = np.full((1, 3, 512, 512), 260.0, dtype=np.float32)
        raw[0, 1, 0, 0] = -5.0
        decoded = erase_bridge.decode_output(raw)
        self.assertEqual(decoded.shape, (512, 512, 3))
        self.assertEqual(decoded.dtype, np.uint8)
        self.assertEqual(int(decoded[0, 0, 0]), 255)
        self.assertEqual(int(decoded[0, 0, 1]), 0)
        self.assertEqual(int(decoded[10, 10, 2]), 255)

    def test_decode_output_handles_hwc_output(self):
        raw = np.full((1, 512, 512, 3), 12.4, dtype=np.float32)
        decoded = erase_bridge.decode_output(raw)
        self.assertEqual(int(decoded[5, 5, 0]), 12)

    def test_decode_output_rejects_bad_shapes_and_nonfinite(self):
        with self.assertRaises(ValueError):
            erase_bridge.decode_output(np.zeros((2, 3, 512, 512), dtype=np.float32))
        with self.assertRaises(ValueError):
            erase_bridge.decode_output(np.zeros((512, 512), dtype=np.float32))
        nan = np.zeros((1, 3, 512, 512), dtype=np.float32)
        nan[0, 0, 0, 0] = np.nan
        with self.assertRaises(ValueError):
            erase_bridge.decode_output(nan)


class CompositeTests(unittest.TestCase):
    def test_composite_preserves_outside_pixels_and_feathers_inside(self):
        pixels = np.full((64, 64, 3), 100, dtype=np.uint8)
        mask = Image.new("L", (64, 64), 0)
        ImageDraw.Draw(mask).rectangle((16, 16, 47, 47), fill=255)
        generated = np.full((64, 64, 3), 200, dtype=np.uint8)

        erase_bridge.composite_into(pixels, generated, mask, 0, 0)

        self.assertEqual(int(pixels[0, 0, 0]), 100)
        self.assertEqual(int(pixels[5, 5, 0]), 100)
        self.assertEqual(int(pixels[32, 32, 0]), 200)
        # The ramp starts at the mask boundary and reaches the full generated
        # fill a few pixels inward.
        boundary = int(pixels[16, 32, 0])
        inner = int(pixels[26, 32, 0])
        self.assertLess(boundary, inner)
        self.assertLess(boundary, 200)
        self.assertLess(inner, 200)
        self.assertEqual(int(pixels[32, 32, 0]), 200)

    def test_composite_respects_origin_offset(self):
        pixels = np.full((40, 40, 3), 50, dtype=np.uint8)
        mask = Image.new("L", (10, 10), 255)
        generated = np.full((10, 10, 3), 250, dtype=np.uint8)

        erase_bridge.composite_into(pixels, generated, mask, 20, 20)

        self.assertEqual(int(pixels[0, 0, 0]), 50)
        self.assertEqual(int(pixels[25, 25, 0]), 250)
        self.assertEqual(int(pixels[19, 25, 0]), 50)


class EraseImagePipelineTests(unittest.TestCase):
    def test_png_crop_preserves_outside_pixels_and_alpha(self):
        with tempfile.TemporaryDirectory() as tmp:
            source = os.path.join(tmp, "source.png")
            output = os.path.join(tmp, "out.png")
            rgba = np.zeros((48, 64, 4), dtype=np.uint8)
            rgba[:, :, 0] = 100
            rgba[:, :, 1] = 150
            rgba[:, :, 2] = 200
            rgba[:, :, 3] = 180
            Image.fromarray(rgba, mode="RGBA").save(source)

            session = FakeInpaintSession()
            regions = [{"x": 0.25, "y": 0.25, "w": 0.5, "h": 0.5}]
            width, height, count = erase_bridge.erase_image(
                session,
                "image",
                "mask",
                "output",
                source,
                output,
                regions,
                "png",
                92,
            )
            self.assertEqual((width, height, count), (64, 48, 1))
            self.assertEqual(session.calls, 1)
            self.assertEqual(session.feeds["image"].shape, (1, 3, 512, 512))

            with Image.open(output) as result:
                self.assertEqual(result.size, (64, 48))
                self.assertEqual(result.mode, "RGBA")
                # Outside the region is bit-identical, including alpha.
                self.assertEqual(result.getpixel((0, 0)), (100, 150, 200, 180))
                # Center was erased to the fill colour and keeps the alpha.
                red, green, blue, alpha = result.getpixel((32, 24))
                self.assertGreater(red, 200)
                self.assertLess(green, 80)
                self.assertLess(blue, 80)
                self.assertEqual(alpha, 180)

    def test_jpeg_output_saves_without_alpha(self):
        with tempfile.TemporaryDirectory() as tmp:
            source = os.path.join(tmp, "source.jpg")
            output = os.path.join(tmp, "out.jpg")
            Image.new("RGB", (64, 48), (90, 120, 150)).save(source, format="JPEG")

            session = FakeInpaintSession()
            regions = [{"x": 0.25, "y": 0.25, "w": 0.5, "h": 0.5}]
            erase_bridge.erase_image(
                session,
                "image",
                "mask",
                "output",
                source,
                output,
                regions,
                "jpeg",
                90,
            )
            with Image.open(output) as result:
                self.assertEqual(result.format, "JPEG")
                self.assertEqual(result.size, (64, 48))
                self.assertEqual(result.mode, "RGB")
                red, _, _ = result.getpixel((32, 24))
                self.assertGreater(red, 180)

    def test_webp_output_preserves_alpha(self):
        with tempfile.TemporaryDirectory() as tmp:
            source = os.path.join(tmp, "source.webp")
            output = os.path.join(tmp, "out.webp")
            rgba = np.zeros((48, 64, 4), dtype=np.uint8)
            rgba[:, :, 3] = 200
            Image.fromarray(rgba, mode="RGBA").save(source)

            session = FakeInpaintSession()
            regions = [{"x": 0.25, "y": 0.25, "w": 0.5, "h": 0.5}]
            erase_bridge.erase_image(
                session,
                "image",
                "mask",
                "output",
                source,
                output,
                regions,
                "webp",
                90,
            )
            with Image.open(output) as result:
                self.assertEqual(result.format, "WEBP")
                self.assertEqual(result.size, (64, 48))
                self.assertEqual(result.mode, "RGBA")
                self.assertEqual(result.getpixel((0, 0))[3], 200)

    def test_large_region_uses_whole_image_downscale(self):
        with tempfile.TemporaryDirectory() as tmp:
            source = os.path.join(tmp, "source.png")
            output = os.path.join(tmp, "out.png")
            pixels = np.full((600, 700, 3), 80, dtype=np.uint8)
            Image.fromarray(pixels, mode="RGB").save(source)

            session = FakeInpaintSession()
            regions = [{"x": 0.05, "y": 0.05, "w": 0.9, "h": 0.9}]
            width, height, _ = erase_bridge.erase_image(
                session,
                "image",
                "mask",
                "output",
                source,
                output,
                regions,
                "png",
                92,
            )
            self.assertEqual((width, height), (700, 600))
            with Image.open(output) as result:
                self.assertEqual(result.size, (700, 600))
                red, _, _ = result.getpixel((350, 300))
                self.assertGreater(red, 200)


if __name__ == "__main__":
    unittest.main()
