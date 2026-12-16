package imaging

import (
	"image"
	"image/color"
	"testing"
)

func assertPixel(t *testing.T, img *image.NRGBA, x, y int, want color.NRGBA) {
	t.Helper()
	got := img.NRGBAAt(x, y)
	if got != want {
		t.Fatalf("pixel (%d,%d) got %+v want %+v", x, y, got, want)
	}
}

func TestCloneNormalizesSubimageBounds(t *testing.T) {
	src := image.NewNRGBA(image.Rect(0, 0, 3, 2))
	src.SetNRGBA(0, 0, color.NRGBA{R: 10, G: 20, B: 30, A: 40})
	src.SetNRGBA(1, 1, color.NRGBA{R: 50, G: 60, B: 70, A: 80})
	src.SetNRGBA(2, 1, color.NRGBA{R: 90, G: 100, B: 110, A: 120})

	sub := src.SubImage(image.Rect(1, 0, 3, 2))
	clone := Clone(sub)

	if clone.Bounds() != image.Rect(0, 0, 2, 2) {
		t.Fatalf("bounds got %v", clone.Bounds())
	}
	assertPixel(t, clone, 0, 0, color.NRGBA{})
	assertPixel(t, clone, 0, 1, color.NRGBA{R: 50, G: 60, B: 70, A: 80})
	assertPixel(t, clone, 1, 1, color.NRGBA{R: 90, G: 100, B: 110, A: 120})
}

func TestCloneConvertsImageTypesToNRGBA(t *testing.T) {
	t.Run("rgba unpremultiplies", func(t *testing.T) {
		src := image.NewRGBA(image.Rect(0, 0, 1, 1))
		src.SetRGBA(0, 0, color.RGBA{R: 100, G: 50, B: 25, A: 200})
		clone := Clone(src)
		assertPixel(t, clone, 0, 0, color.NRGBA{R: 127, G: 63, B: 31, A: 200})
	})

	t.Run("gray replicates channels", func(t *testing.T) {
		src := image.NewGray(image.Rect(0, 0, 1, 1))
		src.SetGray(0, 0, color.Gray{Y: 77})
		clone := Clone(src)
		assertPixel(t, clone, 0, 0, color.NRGBA{R: 77, G: 77, B: 77, A: 255})
	})

	t.Run("ycbcr uses standard conversion", func(t *testing.T) {
		src := image.NewYCbCr(image.Rect(0, 0, 2, 2), image.YCbCrSubsampleRatio444)
		src.Y[0] = 120
		src.Cb[0] = 150
		src.Cr[0] = 190
		clone := Clone(src)
		r, g, b := color.YCbCrToRGB(120, 150, 190)
		assertPixel(t, clone, 0, 0, color.NRGBA{R: r, G: g, B: b, A: 255})
	})

	t.Run("paletted keeps palette alpha", func(t *testing.T) {
		palette := color.Palette{
			color.NRGBA{R: 200, G: 100, B: 50, A: 128},
		}
		src := image.NewPaletted(image.Rect(0, 0, 1, 1), palette)
		src.SetColorIndex(0, 0, 0)
		clone := Clone(src)
		assertPixel(t, clone, 0, 0, color.NRGBA{R: 200, G: 100, B: 50, A: 128})
	})

	t.Run("nil returns empty", func(t *testing.T) {
		clone := Clone(nil)
		if !clone.Bounds().Empty() {
			t.Fatalf("expected empty bounds, got %v", clone.Bounds())
		}
	})
}

func TestCropIntersectsAndNormalizes(t *testing.T) {
	src := image.NewNRGBA(image.Rect(0, 0, 4, 3))
	for y := 0; y < 3; y++ {
		for x := 0; x < 4; x++ {
			src.SetNRGBA(x, y, color.NRGBA{R: uint8(x * 10), G: uint8(y * 10), B: 1, A: 255})
		}
	}

	cropped := Crop(src, image.Rect(1, 1, 3, 3))
	if cropped.Bounds() != image.Rect(0, 0, 2, 2) {
		t.Fatalf("bounds got %v", cropped.Bounds())
	}
	assertPixel(t, cropped, 0, 0, color.NRGBA{R: 10, G: 10, B: 1, A: 255})
	assertPixel(t, cropped, 1, 1, color.NRGBA{R: 20, G: 20, B: 1, A: 255})

	clamped := Crop(src, image.Rect(-5, -5, 2, 2))
	if clamped.Bounds() != image.Rect(0, 0, 2, 2) {
		t.Fatalf("clamped bounds got %v", clamped.Bounds())
	}

	empty := Crop(src, image.Rect(10, 10, 20, 20))
	if !empty.Bounds().Empty() {
		t.Fatalf("expected empty bounds, got %v", empty.Bounds())
	}
}

func TestResizePreservesAspectAndSolidColour(t *testing.T) {
	src := image.NewNRGBA(image.Rect(0, 0, 4, 2))
	fill := color.NRGBA{R: 10, G: 20, B: 30, A: 200}
	for y := 0; y < 2; y++ {
		for x := 0; x < 4; x++ {
			src.SetNRGBA(x, y, fill)
		}
	}

	scaled := Resize(src, 2, 0, Lanczos)
	if scaled.Bounds() != image.Rect(0, 0, 2, 1) {
		t.Fatalf("aspect bounds got %v", scaled.Bounds())
	}
	assertPixel(t, scaled, 0, 0, fill)
	assertPixel(t, scaled, 1, 0, fill)

	byHeight := Resize(src, 0, 4, NearestNeighbor)
	if byHeight.Bounds() != image.Rect(0, 0, 8, 4) {
		t.Fatalf("height aspect bounds got %v", byHeight.Bounds())
	}
	assertPixel(t, byHeight, 7, 3, fill)
}

func TestResizeNearestNeighborBlocks(t *testing.T) {
	src := image.NewNRGBA(image.Rect(0, 0, 2, 2))
	a := color.NRGBA{R: 255, A: 255}
	b := color.NRGBA{G: 255, A: 255}
	c := color.NRGBA{B: 255, A: 255}
	d := color.NRGBA{R: 255, G: 255, B: 255, A: 255}
	src.SetNRGBA(0, 0, a)
	src.SetNRGBA(1, 0, b)
	src.SetNRGBA(0, 1, c)
	src.SetNRGBA(1, 1, d)

	scaled := Resize(src, 4, 4, NearestNeighbor)
	if scaled.Bounds() != image.Rect(0, 0, 4, 4) {
		t.Fatalf("bounds got %v", scaled.Bounds())
	}
	assertPixel(t, scaled, 0, 0, a)
	assertPixel(t, scaled, 1, 1, a)
	assertPixel(t, scaled, 2, 0, b)
	assertPixel(t, scaled, 3, 0, b)
	assertPixel(t, scaled, 2, 1, b)
	assertPixel(t, scaled, 0, 2, c)
	assertPixel(t, scaled, 2, 3, d)
	assertPixel(t, scaled, 3, 3, d)
}

func TestResizeRejectsEmptyRequests(t *testing.T) {
	src := image.NewNRGBA(image.Rect(0, 0, 2, 2))
	for _, size := range [][2]int{{0, 0}, {-1, 2}, {2, -1}} {
		got := Resize(src, size[0], size[1], Lanczos)
		if !got.Bounds().Empty() {
			t.Fatalf("size %v expected empty bounds, got %v", size, got.Bounds())
		}
	}
}

func TestRotateSpecialCases(t *testing.T) {
	src := image.NewNRGBA(image.Rect(0, 0, 2, 1))
	left := color.NRGBA{R: 10, G: 0, B: 0, A: 255}
	right := color.NRGBA{R: 0, G: 20, B: 0, A: 255}
	src.SetNRGBA(0, 0, left)
	src.SetNRGBA(1, 0, right)

	rotated90 := Rotate(src, 90, color.Transparent)
	if rotated90.Bounds() != image.Rect(0, 0, 1, 2) {
		t.Fatalf("rotate90 bounds got %v", rotated90.Bounds())
	}
	assertPixel(t, rotated90, 0, 0, right)
	assertPixel(t, rotated90, 0, 1, left)

	rotated180 := Rotate(src, 180, color.Transparent)
	assertPixel(t, rotated180, 0, 0, right)
	assertPixel(t, rotated180, 1, 0, left)

	rotated270 := Rotate(src, 270, color.Transparent)
	if rotated270.Bounds() != image.Rect(0, 0, 1, 2) {
		t.Fatalf("rotate270 bounds got %v", rotated270.Bounds())
	}
	assertPixel(t, rotated270, 0, 0, left)
	assertPixel(t, rotated270, 0, 1, right)

	normalized := Rotate(src, 450, color.Transparent)
	if normalized.Bounds() != rotated90.Bounds() {
		t.Fatalf("normalized bounds got %v want %v", normalized.Bounds(), rotated90.Bounds())
	}
}

func TestRotateArbitraryAngleUsesBackground(t *testing.T) {
	src := image.NewNRGBA(image.Rect(0, 0, 3, 3))
	for y := 0; y < 3; y++ {
		for x := 0; x < 3; x++ {
			src.SetNRGBA(x, y, color.NRGBA{R: 200, G: 100, B: 50, A: 255})
		}
	}
	bg := color.NRGBA{R: 11, G: 22, B: 33, A: 255}
	rotated := Rotate(src, 30, bg)
	if rotated.Bounds().Dx() <= 3 || rotated.Bounds().Dy() <= 3 {
		t.Fatalf("expected a larger rotated canvas, got %v", rotated.Bounds())
	}
	assertPixel(t, rotated, 0, 0, bg)
	assertPixel(t, rotated, rotated.Bounds().Dx()/2, rotated.Bounds().Dy()/2, color.NRGBA{R: 200, G: 100, B: 50, A: 255})
}

func TestBlurConstantAndTransparent(t *testing.T) {
	src := image.NewNRGBA(image.Rect(0, 0, 5, 4))
	fill := color.NRGBA{R: 40, G: 80, B: 120, A: 255}
	for y := 0; y < 4; y++ {
		for x := 0; x < 5; x++ {
			src.SetNRGBA(x, y, fill)
		}
	}

	blurred := Blur(src, 1.2)
	if blurred.Bounds() != src.Bounds() {
		t.Fatalf("bounds got %v", blurred.Bounds())
	}
	for y := 0; y < 4; y++ {
		for x := 0; x < 5; x++ {
			assertPixel(t, blurred, x, y, fill)
		}
	}

	empty := image.NewNRGBA(image.Rect(0, 0, 4, 4))
	blurredEmpty := Blur(empty, 1.2)
	for i, v := range blurredEmpty.Pix {
		if v != 0 {
			t.Fatalf("transparent blur byte %d got %d want 0", i, v)
		}
	}

	zero := Blur(src, 0)
	assertPixel(t, zero, 0, 0, fill)
}

func TestBlurSpreadsAlpha(t *testing.T) {
	src := image.NewNRGBA(image.Rect(0, 0, 5, 5))
	src.SetNRGBA(2, 2, color.NRGBA{R: 255, G: 255, B: 255, A: 255})

	blurred := Blur(src, 1.0)
	center := blurred.NRGBAAt(2, 2)
	neighbor := blurred.NRGBAAt(2, 1)
	if center.A == 0 || center.A == 255 {
		t.Fatalf("expected center alpha to be partially spread, got %d", center.A)
	}
	if neighbor.A == 0 {
		t.Fatalf("expected neighbor alpha to be non-zero, got %+v", neighbor)
	}
}
