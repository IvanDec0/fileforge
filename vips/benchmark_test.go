package vips

import (
	"bytes"
	"image"
	"image/color"
	"image/png"
	"testing"
)

func benchmarkSourcePNG(b *testing.B, width, height int) []byte {
	b.Helper()
	canvas := image.NewNRGBA(image.Rect(0, 0, width, height))
	state := uint32(0x12345678)
	next := func() uint8 {
		state ^= state << 13
		state ^= state >> 17
		state ^= state << 5
		return uint8(state)
	}
	for y := 0; y < height; y++ {
		for x := 0; x < width; x++ {
			canvas.SetNRGBA(x, y, color.NRGBA{R: next(), G: next(), B: next(), A: 255})
		}
	}
	var buffer bytes.Buffer
	if err := png.Encode(&buffer, canvas); err != nil {
		b.Fatalf("encode benchmark source: %v", err)
	}
	return buffer.Bytes()
}

func BenchmarkTransformJPEGResize(b *testing.B) {
	source := benchmarkSourcePNG(b, 1200, 800)
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		if _, err := Transform(source, Options{Width: 320, Type: FormatJPEG, Quality: 80}); err != nil {
			b.Fatal(err)
		}
	}
}

func BenchmarkTransformPNGResize(b *testing.B) {
	source := benchmarkSourcePNG(b, 800, 600)
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		if _, err := Transform(source, Options{Width: 300, Type: FormatPNG, Compression: 6}); err != nil {
			b.Fatal(err)
		}
	}
}

func BenchmarkReadMetadata(b *testing.B) {
	source := benchmarkSourcePNG(b, 800, 600)
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		if _, err := ReadMetadata(source); err != nil {
			b.Fatal(err)
		}
	}
}

func BenchmarkThumbnail(b *testing.B) {
	source := benchmarkSourcePNG(b, 1200, 800)
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		if _, err := Thumbnail(source, 240, 160, Options{Type: FormatJPEG, Quality: 80}); err != nil {
			b.Fatal(err)
		}
	}
}

func BenchmarkConcurrentTransforms(b *testing.B) {
	source := benchmarkSourcePNG(b, 640, 480)
	b.ReportAllocs()
	b.ResetTimer()
	b.RunParallel(func(pb *testing.PB) {
		for pb.Next() {
			if _, err := Transform(source, Options{Width: 200, Type: FormatJPEG, Quality: 78}); err != nil {
				b.Error(err)
				return
			}
		}
	})
}
