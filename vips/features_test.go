package vips

import (
	"bytes"
	"encoding/base64"
	"errors"
	"image"
	"image/color"
	"image/png"
	"os"
	"path/filepath"
	"sync"
	"testing"
)

func TestDetectFormatMagic(t *testing.T) {
	cases := []struct {
		name string
		data []byte
		want Format
	}{
		{"jpeg", []byte{0xFF, 0xD8, 0xFF, 0xE0}, FormatJPEG},
		{"png", []byte{0x89, 'P', 'N', 'G', 0x0D, 0x0A, 0x1A, 0x0A}, FormatPNG},
		{"gif", []byte("GIF89a"), FormatGIF},
		{"tiff-le", []byte{'I', 'I', 0x2A, 0x00}, FormatTIFF},
		{"tiff-be", []byte{'M', 'M', 0x00, 0x2A}, FormatTIFF},
		{"webp", append([]byte("RIFF\x00\x00\x00\x00"), []byte("WEBP")...), FormatWebP},
		{"pdf", []byte("%PDF-1.7"), FormatPDF},
		{"svg", []byte(`<?xml version="1.0"?><svg xmlns="http://www.w3.org/2000/svg"></svg>`), FormatSVG},
		{"qoi", []byte("qoif\x00\x00"), FormatQOI},
		{"jxl-codestream", []byte{0xFF, 0x0A, 0x00}, FormatJXL},
		{"avif", []byte{0x00, 0x00, 0x00, 0x18, 'f', 't', 'y', 'p', 'a', 'v', 'i', 'f', 0, 0, 0, 0}, FormatAVIF},
		{"heic", []byte{0x00, 0x00, 0x00, 0x18, 'f', 't', 'y', 'p', 'h', 'e', 'i', 'c', 0, 0, 0, 0}, FormatHEIF},
		{"bmp", append([]byte("BM"), make([]byte, 12)...), FormatBMP},
		{"unknown", []byte("hello world"), FormatUnknown},
		{"empty", nil, FormatUnknown},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := DetectFormat(tc.data); got != tc.want {
				t.Fatalf("DetectFormat = %s, want %s", got, tc.want)
			}
		})
	}
}

func TestFormatMetadataAndParsing(t *testing.T) {
	formats := AllFormats()
	if len(formats) == 0 {
		t.Fatal("expected formats")
	}
	seen := make(map[Format]bool, len(formats))
	for _, format := range formats {
		if seen[format] {
			t.Fatalf("duplicate format %s", format)
		}
		seen[format] = true
		if format.String() == "" || format.String() == "unknown" {
			t.Fatalf("format %d has no name", format)
		}
	}
	parsed, ok := ParseFormat("JPG")
	if !ok || parsed != FormatJPEG || parsed.Extension() != "jpg" || parsed.MIME() != "image/jpeg" {
		t.Fatalf("ParseFormat JPG = %v %v", parsed, ok)
	}
	fromExt, ok := FormatFromExtension("photo.Heic")
	if !ok || fromExt != FormatHEIF {
		t.Fatalf("FormatFromExtension = %v %v", fromExt, ok)
	}
	if _, ok := ParseFormat("nope"); ok {
		t.Fatal("expected unknown format parse to fail")
	}
	if Format(999).String() != "unknown" {
		t.Fatal("unknown format String must be unknown")
	}
}

func TestDetectTinyAVIFAndHEIFBrands(t *testing.T) {
	avif, err := base64.StdEncoding.DecodeString("AAAAHGZ0eXBhdmlmAAAAAG1pZjFhdmlmbWlhZgAAANZtZXRhAAAAAAAAACFoZGxyAAAAAAAAAABwaWN0AAAAAAAAAAAAAAAAAAAAACJpbG9jAAAAAERAAAEAAQAAAAAA+gABAAAAAAAAAB8AAAAjaWluZgAAAAAAAQAAABVpbmZlAgAAAAABAABhdjAxAAAAAA5waXRtAAAAAAABAAAAVmlwcnAAAAA4aXBjbwAAAAxhdjFDgQAMAAAAABRpc3BlAAAAAAAAAAIAAAACAAAAEHBpeGkAAAAAAwgICAAAABZpcG1hAAAAAAAAAAEAAQOBAgMAAAAnbWRhdBIACggYADaICGg0IDIRHEeHhd3AACwAAJA1jjx+iFA=")
	if err != nil {
		t.Fatalf("decode base64: %v", err)
	}
	if got := DetectFormat(avif); got != FormatAVIF {
		t.Fatalf("DetectFormat(tiny AVIF) = %s", got)
	}
	meta, err := ReadMetadata(avif)
	if err != nil {
		t.Fatalf("ReadMetadata(tiny AVIF): %v", err)
	}
	if meta.Size.Width != 2 || meta.Size.Height != 2 {
		t.Fatalf("tiny AVIF size = %+v", meta.Size)
	}
}

func TestSizeAndMetadataFromFile(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "sample.png")
	data := encodeTestPNG(t, 18, 7, true)
	if err := os.WriteFile(path, data, 0o644); err != nil {
		t.Fatalf("write file: %v", err)
	}
	size, err := ReadSizeFile(path)
	if err != nil || size.Width != 18 || size.Height != 7 {
		t.Fatalf("ReadSizeFile = %+v err=%v", size, err)
	}
	meta, err := ReadMetadataFile(path)
	if err != nil || meta.Format != FormatPNG || !meta.Alpha {
		t.Fatalf("ReadMetadataFile = %+v err=%v", meta, err)
	}
	img, err := OpenFile(path, WithAccess(AccessRandom))
	if err != nil {
		t.Fatalf("OpenFile: %v", err)
	}
	defer img.Close()
	out, err := img.Encode(Options{Type: FormatJPEG, Quality: 82})
	if err != nil {
		t.Fatalf("encode file image: %v", err)
	}
	if DetectFormat(out) != FormatJPEG {
		t.Fatalf("file encode format = %s", DetectFormat(out))
	}

	jpegData := encodeTestJPEG(t, 60, 30)
	jpegPath := filepath.Join(dir, "sample.jpg")
	if err := os.WriteFile(jpegPath, jpegData, 0o644); err != nil {
		t.Fatalf("write jpeg: %v", err)
	}
	shrunk, err := OpenFile(jpegPath, WithShrinkOnLoad(2))
	if err != nil {
		t.Fatalf("OpenFile with shrink: %v", err)
	}
	defer shrunk.Close()
	if size := shrunk.Size(); size.Width != 30 || size.Height != 15 {
		t.Fatalf("OpenFile shrink size = %+v, want 30x15", size)
	}
	buffered, err := OpenBuffer(jpegData, WithAccess(AccessRandom), WithShrinkOnLoad(2))
	if err != nil {
		t.Fatalf("OpenBuffer with options: %v", err)
	}
	defer buffered.Close()
	if size := buffered.Size(); size.Width != 30 || size.Height != 15 {
		t.Fatalf("OpenBuffer shrink size = %+v, want 30x15", size)
	}
}

func TestCloseIdempotentAndErrors(t *testing.T) {
	img, err := OpenBuffer(encodeTestPNG(t, 6, 4, false))
	if err != nil {
		t.Fatalf("open: %v", err)
	}
	if img.Closed() {
		t.Fatal("image should be open")
	}
	if err := img.Close(); err != nil {
		t.Fatalf("close: %v", err)
	}
	if err := img.Close(); err != nil {
		t.Fatalf("second close: %v", err)
	}
	if !img.Closed() {
		t.Fatal("image should be closed")
	}
	if _, err := img.Encode(Options{}); !errors.Is(err, ErrClosed) {
		t.Fatalf("encode after close error = %v", err)
	}
	if _, err := OpenBuffer(nil); !errors.Is(err, ErrEmptyInput) {
		t.Fatalf("empty input error = %v", err)
	}
	if _, err := OpenBuffer([]byte("hello world this is not an image")); !errors.Is(err, ErrUnsupportedFormat) {
		t.Fatalf("garbage error = %v", err)
	}
	var nilImage *Image
	if _, err := nilImage.Encode(Options{}); !errors.Is(err, ErrClosed) {
		t.Fatalf("nil image error = %v", err)
	}
}

func TestOptionValidationAndMaxDimension(t *testing.T) {
	src := encodeTestPNG(t, 20, 10, false)
	if _, err := Transform(src, Options{Width: -1}); !errors.Is(err, ErrInvalidOption) {
		t.Fatalf("negative width error = %v", err)
	}
	if _, err := Transform(src, Options{Quality: 101}); !errors.Is(err, ErrInvalidOption) {
		t.Fatalf("quality error = %v", err)
	}
	if _, err := Transform(src, Options{Compression: 10}); !errors.Is(err, ErrInvalidOption) {
		t.Fatalf("compression error = %v", err)
	}
	if _, err := Transform(src, Options{Rotate: Angle(30)}); !errors.Is(err, ErrInvalidOption) {
		t.Fatalf("angle error = %v", err)
	}
	if _, err := Transform(src, Options{Type: FormatSVG}); !errors.Is(err, ErrUnsupportedSave) {
		t.Fatalf("svg save error = %v", err)
	}

	SetMaxDimension(8)
	defer SetMaxDimension(0)
	if _, err := Transform(src, Options{Width: 12}); !errors.Is(err, ErrDimensionTooLarge) {
		t.Fatalf("max dimension error = %v", err)
	}
	if _, err := Transform(src, Options{Width: 8}); err != nil {
		t.Fatalf("within max dimension: %v", err)
	}
	if err := Configure(Config{MaxDimension: -1}); err == nil {
		t.Fatal("expected negative configure error")
	}
}

func TestConfigureAndStats(t *testing.T) {
	original := Configuration()
	defer func() { _ = Configure(original) }()
	if err := Configure(Config{Concurrency: 2, CacheMaxMem: 16 * 1024 * 1024, CacheMaxOps: 100, MaxDimension: 0}); err != nil {
		t.Fatalf("configure: %v", err)
	}
	if got := EffectiveConcurrency(); got != 2 {
		t.Fatalf("effective concurrency = %d, want 2", got)
	}
	if cfg := Configuration(); cfg.Concurrency != 2 || cfg.CacheMaxMem != 16*1024*1024 {
		t.Fatalf("configuration = %+v", cfg)
	}
	_ = MemoryStats()
}

func TestTrimEmbedAndGeometryMethods(t *testing.T) {
	// White canvas with a colored 20x10 center inside an 8px border.
	canvas := image.NewNRGBA(image.Rect(0, 0, 36, 26))
	for y := 0; y < 26; y++ {
		for x := 0; x < 36; x++ {
			canvas.SetNRGBA(x, y, color.NRGBA{R: 255, G: 255, B: 255, A: 255})
		}
	}
	for y := 8; y < 18; y++ {
		for x := 8; x < 28; x++ {
			canvas.SetNRGBA(x, y, color.NRGBA{R: 200, G: 30, B: 40, A: 255})
		}
	}
	var buf bytes.Buffer
	if err := png.Encode(&buf, canvas); err != nil {
		t.Fatalf("encode trim fixture: %v", err)
	}
	white := ColorWhite
	trimmed, err := Transform(buf.Bytes(), Options{Trim: true, Background: &white, Threshold: 10, Type: FormatPNG})
	if err != nil {
		t.Fatalf("trim: %v", err)
	}
	size, err := ReadSize(trimmed)
	if err != nil {
		t.Fatalf("trim size: %v", err)
	}
	if size.Width != 20 || size.Height != 10 {
		t.Fatalf("trimmed size = %dx%d, want 20x10", size.Width, size.Height)
	}

	small := encodeTestPNG(t, 20, 10, false)
	embedded, err := Transform(small, Options{Embed: true, Enlarge: true, Width: 40, Height: 40, Extend: ExtendBackground, Background: &white, Type: FormatPNG})
	if err != nil {
		t.Fatalf("embed: %v", err)
	}
	embedSize, _ := ReadSize(embedded)
	if embedSize.Width != 40 || embedSize.Height != 40 {
		t.Fatalf("embedded size = %+v", embedSize)
	}
	decoded, err := png.Decode(bytes.NewReader(embedded))
	if err != nil {
		t.Fatalf("decode embedded: %v", err)
	}
	corner := decoded.At(0, 0)
	r, g, b, _ := corner.RGBA()
	if r>>8 < 250 || g>>8 < 250 || b>>8 < 250 {
		t.Fatalf("embedded corner = %d,%d,%d, want white", r>>8, g>>8, b>>8)
	}

	img, err := OpenBuffer(small)
	if err != nil {
		t.Fatalf("open: %v", err)
	}
	defer img.Close()
	extracted, err := img.ExtractArea(2, 1, 10, 6)
	if err != nil {
		t.Fatalf("extract area: %v", err)
	}
	extractedSize := extracted.Size()
	extracted.Close()
	if extractedSize.Width != 10 || extractedSize.Height != 6 {
		t.Fatalf("extracted size = %+v", extractedSize)
	}
	rotated, err := img.Transform(Options{Rotate: Angle90})
	if err != nil {
		t.Fatalf("rotate transform: %v", err)
	}
	rotatedSize := rotated.Size()
	rotated.Close()
	if rotatedSize.Width != 10 || rotatedSize.Height != 20 {
		t.Fatalf("rotated size = %+v", rotatedSize)
	}
}

func TestRotateDegreesAndAngles(t *testing.T) {
	src := encodeTestPNG(t, 40, 20, false)
	out, err := Transform(src, Options{RotateDegrees: 30, Type: FormatPNG})
	if err != nil {
		t.Fatalf("rotate degrees: %v", err)
	}
	if size, err := ReadSize(out); err != nil || size.Width <= 40 || size.Height <= 20 {
		t.Fatalf("rotate degrees size = %+v err=%v", size, err)
	}
	out45, err := Transform(src, Options{Rotate: Angle45, Type: FormatPNG})
	if err != nil {
		t.Fatalf("rotate 45: %v", err)
	}
	if size, err := ReadSize(out45); err != nil || size.Width <= 40 || size.Height <= 20 {
		t.Fatalf("rotate 45 size = %+v err=%v", size, err)
	}
}

func TestEffectsAndColourOperations(t *testing.T) {
	src := encodeTestPNG(t, 32, 24, false)
	effects := []Options{
		{Invert: true},
		{Normalize: true},
		{Brightness: 20},
		{Contrast: 1.2},
		{Gamma: 1.4},
		{GaussianBlur: GaussianBlur{Sigma: 1.5}},
		{Sharpen: Sharpen{Radius: 2, Y2: 1, Y3: 1, M1: 0.5, M2: 0.5}},
	}
	for index, effect := range effects {
		effect.Type = FormatPNG
		out, err := Transform(src, effect)
		if err != nil {
			t.Fatalf("effect %d: %v", index, err)
		}
		size, err := ReadSize(out)
		if err != nil || size.Width != 32 || size.Height != 24 {
			t.Fatalf("effect %d size = %+v err=%v", index, size, err)
		}
	}
	// Invert must actually flip pixel values.
	base := decodePixel(t, src, 4, 4)
	invertedData, err := Transform(src, Options{Invert: true, Type: FormatPNG})
	if err != nil {
		t.Fatalf("invert: %v", err)
	}
	inverted := decodePixel(t, invertedData, 4, 4)
	if inverted.R == base.R && inverted.G == base.G && inverted.B == base.B {
		t.Fatal("invert did not change pixels")
	}
}

func decodePixel(t *testing.T, data []byte, x, y int) color.NRGBA {
	t.Helper()
	decoded, err := png.Decode(bytes.NewReader(data))
	if err != nil {
		t.Fatalf("decode png: %v", err)
	}
	r, g, b, a := decoded.At(x, y).RGBA()
	return color.NRGBA{R: uint8(r >> 8), G: uint8(g >> 8), B: uint8(b >> 8), A: uint8(a >> 8)}
}

func TestProbesAndLosslessEncoding(t *testing.T) {
	if !IsLoadSupported(FormatPNG) || !IsSaveSupported(FormatJPEG) {
		t.Fatal("expected PNG load and JPEG save support")
	}
	if IsSaveSupported(FormatUnknown) || TrySaveSupport(FormatUnknown) || TrySaveSupport(FormatSVG) {
		t.Fatal("unknown/SVG save should be unsupported")
	}
	if formats := SupportedFormats(); len(formats) == 0 {
		t.Fatal("expected some supported formats")
	}
	src := encodeTestPNG(t, 32, 24, true)
	if IsSaveSupported(FormatWebP) {
		out, err := Transform(src, Options{Type: FormatWebP, Lossless: true, Quality: 80})
		if err != nil {
			t.Fatalf("lossless webp: %v", err)
		}
		if DetectFormat(out) != FormatWebP {
			t.Fatalf("webp format = %s", DetectFormat(out))
		}
	}
	if IsSaveSupported(FormatPNG) {
		out, err := Transform(src, Options{Type: FormatPNG, Compression: 9, Palette: true, Quality: 80})
		if err != nil {
			t.Fatalf("palette png: %v", err)
		}
		if DetectFormat(out) != FormatPNG {
			t.Fatalf("palette png format = %s", DetectFormat(out))
		}
	}
}

func TestConcurrentEncodeAndClose(t *testing.T) {
	src := encodeTestPNG(t, 80, 60, true)
	img, err := OpenBuffer(src)
	if err != nil {
		t.Fatalf("open: %v", err)
	}
	var wg sync.WaitGroup
	errs := make(chan error, 16)
	for index := 0; index < 8; index++ {
		wg.Add(1)
		go func(index int) {
			defer wg.Done()
			opts := Options{Type: FormatJPEG, Quality: 50 + index*5, Width: 40 + index}
			if out, encodeErr := img.Encode(opts); encodeErr != nil && !errors.Is(encodeErr, ErrClosed) {
				errs <- encodeErr
				return
			} else if encodeErr == nil && DetectFormat(out) != FormatJPEG {
				errs <- errors.New("unexpected output format")
			}
			_, _ = img.Metadata()
		}(index)
	}
	wg.Wait()
	close(errs)
	for err := range errs {
		t.Fatalf("concurrent encode: %v", err)
	}
	if err := img.Close(); err != nil {
		t.Fatalf("close: %v", err)
	}
}

func TestThumbnailErrors(t *testing.T) {
	src := encodeTestPNG(t, 10, 10, false)
	if _, err := Thumbnail(src, 0, 10, Options{}); !errors.Is(err, ErrInvalidOption) {
		t.Fatalf("zero width error = %v", err)
	}
	if _, err := Thumbnail(src, 10, -1, Options{}); !errors.Is(err, ErrInvalidOption) {
		t.Fatalf("negative height error = %v", err)
	}
	if _, err := Thumbnail(nil, 10, 10, Options{}); !errors.Is(err, ErrEmptyInput) {
		t.Fatalf("empty thumbnail error = %v", err)
	}
}
