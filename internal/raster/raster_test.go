package raster

import (
	"bytes"
	"image"
	"image/color"
	"image/png"
	"testing"

	"golang.org/x/image/font"
	"golang.org/x/image/font/gofont/goregular"
	"golang.org/x/image/font/opentype"
)

func solidContext(t *testing.T, w, h int, fill color.NRGBA) *Context {
	t.Helper()
	ctx := NewContext(w, h)
	ctx.SetRGBA255(int(fill.R), int(fill.G), int(fill.B), int(fill.A))
	ctx.Clear()
	return ctx
}

func rgbaPixel(t *testing.T, ctx *Context, x, y int) color.NRGBA {
	t.Helper()
	got := ctx.Image().(*image.RGBA).RGBAAt(x, y)
	return color.NRGBAModel.Convert(got).(color.NRGBA)
}

func testFace(t *testing.T, size float64) font.Face {
	t.Helper()
	parsed, err := opentype.Parse(goregular.TTF)
	if err != nil {
		t.Fatalf("parse font: %v", err)
	}
	face, err := opentype.NewFace(parsed, &opentype.FaceOptions{Size: size, DPI: 72})
	if err != nil {
		t.Fatalf("new face: %v", err)
	}
	return face
}

func TestContextClearAndEncodePNG(t *testing.T) {
	ctx := solidContext(t, 6, 4, color.NRGBA{R: 10, G: 20, B: 30, A: 255})
	if got := rgbaPixel(t, ctx, 0, 0); got != (color.NRGBA{R: 10, G: 20, B: 30, A: 255}) {
		t.Fatalf("pixel got %+v", got)
	}
	if ctx.Width() != 6 || ctx.Height() != 4 {
		t.Fatalf("size got %dx%d", ctx.Width(), ctx.Height())
	}
	var buf bytes.Buffer
	if err := ctx.EncodePNG(&buf); err != nil {
		t.Fatalf("encode png: %v", err)
	}
	decoded, err := png.Decode(&buf)
	if err != nil {
		t.Fatalf("decode png: %v", err)
	}
	if decoded.Bounds() != image.Rect(0, 0, 6, 4) {
		t.Fatalf("decoded bounds got %v", decoded.Bounds())
	}
}

func TestNewContextForImageCopiesSource(t *testing.T) {
	src := image.NewNRGBA(image.Rect(0, 0, 2, 2))
	src.SetNRGBA(0, 0, color.NRGBA{R: 255, G: 0, B: 0, A: 255})
	src.SetNRGBA(1, 0, color.NRGBA{R: 0, G: 255, B: 0, A: 128})
	ctx := NewContextForImage(src)
	if got := rgbaPixel(t, ctx, 0, 0); got != (color.NRGBA{R: 255, G: 0, B: 0, A: 255}) {
		t.Fatalf("copy pixel got %+v", got)
	}
}

func TestDrawStringAndMeasure(t *testing.T) {
	ctx := solidContext(t, 220, 80, color.NRGBA{R: 255, G: 255, B: 255, A: 255})
	face := testFace(t, 32)
	ctx.SetFontFace(face)
	ctx.SetRGBA255(0, 0, 0, 255)

	width, height := ctx.MeasureString("FileForge")
	if width <= 0 || height <= 0 {
		t.Fatalf("expected positive text metrics, got %.2fx%.2f", width, height)
	}
	ctx.DrawString("FileForge", 10, 50)

	changed := 0
	for y := 0; y < 80; y++ {
		for x := 0; x < 220; x++ {
			if got := rgbaPixel(t, ctx, x, y); got.R < 128 {
				changed++
			}
		}
	}
	if changed == 0 {
		t.Fatal("expected DrawString to paint glyph pixels")
	}
}

func TestDrawStringAnchoredCenters(t *testing.T) {
	ctx := solidContext(t, 200, 80, color.NRGBA{R: 255, G: 255, B: 255, A: 255})
	ctx.SetFontFace(testFace(t, 28))
	ctx.SetRGBA255(0, 0, 0, 255)
	ctx.DrawStringAnchored("CENTER", 100, 40, 0.5, 0.5)

	minX, maxX := 200, -1
	for x := 0; x < 200; x++ {
		for y := 0; y < 80; y++ {
			if rgbaPixel(t, ctx, x, y).R < 128 {
				if x < minX {
					minX = x
				}
				if x > maxX {
					maxX = x
				}
			}
		}
	}
	if maxX < 0 {
		t.Fatal("expected anchored text pixels")
	}
	mid := float64(minX+maxX) / 2
	if mid < 85 || mid > 115 {
		t.Fatalf("expected centered text around x=100, ink spans %d..%d", minX, maxX)
	}
}

func TestDrawImageAndAnchored(t *testing.T) {
	ctx := solidContext(t, 20, 20, color.NRGBA{R: 255, G: 255, B: 255, A: 255})
	im := image.NewNRGBA(image.Rect(0, 0, 4, 4))
	for y := 0; y < 4; y++ {
		for x := 0; x < 4; x++ {
			im.SetNRGBA(x, y, color.NRGBA{R: 200, G: 10, B: 10, A: 255})
		}
	}
	ctx.DrawImage(im, 2, 3)
	if got := rgbaPixel(t, ctx, 2, 3); got != (color.NRGBA{R: 200, G: 10, B: 10, A: 255}) {
		t.Fatalf("draw image pixel got %+v", got)
	}
	ctx.DrawImageAnchored(im, 15, 15, 0.5, 0.5)
	if got := rgbaPixel(t, ctx, 15, 15); got != (color.NRGBA{R: 200, G: 10, B: 10, A: 255}) {
		t.Fatalf("anchored image pixel got %+v", got)
	}
	ctx.DrawImage(im, -2, 18)
	if got := rgbaPixel(t, ctx, 0, 18); got != (color.NRGBA{R: 200, G: 10, B: 10, A: 255}) {
		t.Fatalf("clipped image pixel got %+v", got)
	}
}

func TestFillRectangleWithAlpha(t *testing.T) {
	ctx := solidContext(t, 10, 10, color.NRGBA{R: 255, G: 255, B: 255, A: 255})
	ctx.SetRGBA255(255, 0, 0, 128)
	ctx.DrawRectangle(2, 2, 4, 4)
	ctx.Fill()

	inside := rgbaPixel(t, ctx, 4, 4)
	if inside.R != 255 || inside.G < 120 || inside.G > 135 || inside.B < 120 || inside.B > 135 {
		t.Fatalf("expected translucent red blend inside, got %+v", inside)
	}
	if got := rgbaPixel(t, ctx, 0, 0); got != (color.NRGBA{R: 255, G: 255, B: 255, A: 255}) {
		t.Fatalf("expected outside pixel untouched, got %+v", got)
	}
	if got := rgbaPixel(t, ctx, 6, 5); got != (color.NRGBA{R: 255, G: 255, B: 255, A: 255}) {
		t.Fatalf("expected pixel beyond rectangle untouched, got %+v", got)
	}
}

func TestStrokeRectangleCornerAndInterior(t *testing.T) {
	ctx := solidContext(t, 20, 20, color.NRGBA{R: 255, G: 255, B: 255, A: 255})
	ctx.SetRGBA255(0, 0, 0, 255)
	ctx.SetLineWidth(2)
	ctx.DrawRectangle(3, 3, 10, 10)
	ctx.Stroke()

	for _, pt := range []image.Point{{5, 3}, {3, 5}, {12, 8}, {8, 12}} {
		if got := rgbaPixel(t, ctx, pt.X, pt.Y); got.R > 20 {
			t.Fatalf("expected stroke pixel at %v to be dark, got %+v", pt, got)
		}
	}
	if got := rgbaPixel(t, ctx, 8, 8); got != (color.NRGBA{R: 255, G: 255, B: 255, A: 255}) {
		t.Fatalf("expected interior untouched, got %+v", got)
	}
	if got := rgbaPixel(t, ctx, 1, 1); got != (color.NRGBA{R: 255, G: 255, B: 255, A: 255}) {
		t.Fatalf("expected outside untouched, got %+v", got)
	}
}

func TestStrokeLineRoundCaps(t *testing.T) {
	ctx := solidContext(t, 20, 12, color.NRGBA{R: 255, G: 255, B: 255, A: 255})
	ctx.SetRGBA255(0, 0, 0, 255)
	ctx.SetLineWidth(3)
	ctx.DrawLine(5, 6, 14, 6)
	ctx.Stroke()

	for _, pt := range []image.Point{{9, 5}, {9, 6}, {5, 6}, {14, 6}, {4, 6}} {
		if got := rgbaPixel(t, ctx, pt.X, pt.Y); got.R > 40 {
			t.Fatalf("expected line pixel at %v to be dark, got %+v", pt, got)
		}
	}
	if got := rgbaPixel(t, ctx, 9, 1); got != (color.NRGBA{R: 255, G: 255, B: 255, A: 255}) {
		t.Fatalf("expected far pixel untouched, got %+v", got)
	}
}

func TestStrokeTranslucentRectangleDoesNotDoubleBlend(t *testing.T) {
	ctx := solidContext(t, 20, 20, color.NRGBA{R: 255, G: 255, B: 255, A: 255})
	ctx.SetRGBA255(0, 0, 0, 128)
	ctx.SetLineWidth(4)
	ctx.DrawRectangle(4, 4, 12, 12)
	ctx.Stroke()

	edge := rgbaPixel(t, ctx, 10, 4)
	corner := rgbaPixel(t, ctx, 4, 4)
	if edge.G < 110 || edge.G > 145 {
		t.Fatalf("expected translucent edge blend, got %+v", edge)
	}
	if diff := int(corner.G) - int(edge.G); diff < -8 || diff > 8 {
		t.Fatalf("expected corner and edge to share one coverage blend, edge=%+v corner=%+v", edge, corner)
	}
}
