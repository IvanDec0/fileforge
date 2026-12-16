package vips

import (
	"bytes"
	"image"
	"image/color"
	"image/jpeg"
	"image/png"
	"testing"
)

func encodeTestPNG(t *testing.T, width, height int, alpha bool) []byte {
	t.Helper()
	var img image.Image
	if alpha {
		canvas := image.NewNRGBA(image.Rect(0, 0, width, height))
		for y := 0; y < height; y++ {
			for x := 0; x < width; x++ {
				canvas.SetNRGBA(x, y, color.NRGBA{R: uint8((x * 9) % 256), G: uint8((y * 11) % 256), B: 120, A: 200})
			}
		}
		img = canvas
	} else {
		canvas := image.NewRGBA(image.Rect(0, 0, width, height))
		for y := 0; y < height; y++ {
			for x := 0; x < width; x++ {
				canvas.SetRGBA(x, y, color.RGBA{R: uint8((x * 9) % 256), G: uint8((y * 11) % 256), B: 120, A: 200})
			}
		}
		img = canvas
	}
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		t.Fatalf("encode png: %v", err)
	}
	return buf.Bytes()
}

func encodeTestJPEG(t *testing.T, width, height int) []byte {
	t.Helper()
	canvas := image.NewRGBA(image.Rect(0, 0, width, height))
	for y := 0; y < height; y++ {
		for x := 0; x < width; x++ {
			canvas.SetRGBA(x, y, color.RGBA{R: uint8((x * 5) % 256), G: uint8((y * 7) % 256), B: 90, A: 255})
		}
	}
	var buf bytes.Buffer
	if err := jpeg.Encode(&buf, canvas, &jpeg.Options{Quality: 90}); err != nil {
		t.Fatalf("encode jpeg: %v", err)
	}
	return buf.Bytes()
}

func withTestEXIFOrientation(t *testing.T, data []byte, orientation int) []byte {
	t.Helper()
	if orientation <= 0 {
		return data
	}
	if len(data) < 2 || data[0] != 0xFF || data[1] != 0xD8 {
		t.Fatal("jpeg fixture does not start with SOI")
	}
	tiff := []byte{
		'I', 'I', 0x2A, 0x00, 0x08, 0x00, 0x00, 0x00,
		0x01, 0x00,
		0x12, 0x01,
		0x03, 0x00,
		0x01, 0x00, 0x00, 0x00,
		byte(orientation), byte(orientation >> 8), 0x00, 0x00,
		0x00, 0x00, 0x00, 0x00,
	}
	payload := append([]byte("Exif\x00\x00"), tiff...)
	length := len(payload) + 2
	segment := []byte{0xFF, 0xE1, byte(length >> 8), byte(length)}
	segment = append(segment, payload...)
	injected := make([]byte, 0, len(data)+len(segment))
	injected = append(injected, data[:2]...)
	injected = append(injected, segment...)
	injected = append(injected, data[2:]...)
	return injected
}

func TestVersionInfo(t *testing.T) {
	if Version() == "" {
		t.Fatal("expected a libvips version string")
	}
	if MajorVersion() != 8 {
		t.Fatalf("unexpected major version %d", MajorVersion())
	}
	if EffectiveConcurrency() <= 0 {
		t.Fatalf("unexpected concurrency %d", EffectiveConcurrency())
	}
}

func TestTransformResizeAndFormat(t *testing.T) {
	src := encodeTestPNG(t, 40, 20, false)
	out, err := Transform(src, Options{Width: 20, Type: FormatJPEG, Quality: 85})
	if err != nil {
		t.Fatalf("transform: %v", err)
	}
	if got := DetectFormat(out); got != FormatJPEG {
		t.Fatalf("format = %s, want jpeg", got)
	}
	size, err := ReadSize(out)
	if err != nil {
		t.Fatalf("read size: %v", err)
	}
	if size.Width != 20 || size.Height != 10 {
		t.Fatalf("size = %dx%d, want 20x10", size.Width, size.Height)
	}
}

func TestOpenBufferCopiesInput(t *testing.T) {
	src := encodeTestPNG(t, 12, 8, true)
	img, err := OpenBuffer(src)
	if err != nil {
		t.Fatalf("open: %v", err)
	}
	defer img.Close()
	for i := range src {
		src[i] = 0
	}
	out, err := img.Encode(Options{Type: FormatPNG})
	if err != nil {
		t.Fatalf("encode after mutating input: %v", err)
	}
	size, err := ReadSize(out)
	if err != nil || size.Width != 12 || size.Height != 8 {
		t.Fatalf("size after mutation = %+v err=%v", size, err)
	}
}

func TestMetadata(t *testing.T) {
	src := encodeTestPNG(t, 16, 9, true)
	meta, err := ReadMetadata(src)
	if err != nil {
		t.Fatalf("metadata: %v", err)
	}
	if meta.Size.Width != 16 || meta.Size.Height != 9 {
		t.Fatalf("size = %+v", meta.Size)
	}
	if !meta.Alpha {
		t.Fatal("expected alpha")
	}
	if meta.Channels != 4 {
		t.Fatalf("channels = %d, want 4", meta.Channels)
	}
	if meta.Type != "png" || meta.Format != FormatPNG {
		t.Fatalf("type = %q format = %v", meta.Type, meta.Format)
	}
}

func TestEncodeFormats(t *testing.T) {
	src := encodeTestPNG(t, 24, 16, false)
	formats := []Format{FormatJPEG, FormatPNG, FormatWebP, FormatTIFF, FormatGIF}
	if IsSaveSupported(FormatAVIF) && TrySaveSupport(FormatAVIF) {
		formats = append(formats, FormatAVIF)
	}
	if IsSaveSupported(FormatJXL) && TrySaveSupport(FormatJXL) {
		formats = append(formats, FormatJXL)
	}
	if IsSaveSupported(FormatQOI) && TrySaveSupport(FormatQOI) {
		formats = append(formats, FormatQOI)
	}
	for _, format := range formats {
		out, err := Convert(src, format)
		if err != nil {
			t.Fatalf("convert to %s: %v", format, err)
		}
		if got := DetectFormat(out); got != format {
			t.Fatalf("converted format = %s, want %s", got, format)
		}
		size, err := ReadSize(out)
		if err != nil {
			t.Fatalf("read size %s: %v", format, err)
		}
		if size.Width != 24 || size.Height != 16 {
			t.Fatalf("%s size = %dx%d", format, size.Width, size.Height)
		}
	}
}

func TestInterpretationGrayscale(t *testing.T) {
	src := encodeTestPNG(t, 24, 16, false)
	out, err := Transform(src, Options{
		Width:          9,
		Height:         8,
		Force:          true,
		Type:           FormatPNG,
		Interpretation: InterpretationBW,
	})
	if err != nil {
		t.Fatalf("grayscale transform: %v", err)
	}
	decoded, err := png.Decode(bytes.NewReader(out))
	if err != nil {
		t.Fatalf("decode grayscale output: %v", err)
	}
	if decoded.Bounds().Dx() != 9 || decoded.Bounds().Dy() != 8 {
		t.Fatalf("bounds = %v", decoded.Bounds())
	}
}

func TestErrors(t *testing.T) {
	if _, err := OpenBuffer(nil); err == nil {
		t.Fatal("expected empty input error")
	}
	if _, err := OpenBuffer([]byte("not an image")); err == nil {
		t.Fatal("expected unsupported format error")
	}
	img, err := OpenBuffer(encodeTestPNG(t, 8, 8, false))
	if err != nil {
		t.Fatalf("open: %v", err)
	}
	if err := img.Close(); err != nil {
		t.Fatalf("close: %v", err)
	}
	if _, err := img.Encode(Options{}); err == nil {
		t.Fatal("expected closed error")
	}
}

func TestOrientationMetadataAndAutoOrient(t *testing.T) {
	base := encodeTestJPEG(t, 30, 15)
	for _, orientation := range []int{2, 3, 4, 5, 6, 7, 8} {
		tagged := withTestEXIFOrientation(t, base, orientation)
		meta, err := ReadMetadata(tagged)
		if err != nil {
			t.Fatalf("orientation %d metadata: %v", orientation, err)
		}
		if meta.Orientation != orientation {
			t.Fatalf("orientation = %d, want %d", meta.Orientation, orientation)
		}
		if meta.EXIF.Orientation != orientation {
			t.Fatalf("EXIF orientation = %d, want %d", meta.EXIF.Orientation, orientation)
		}
		oriented, err := AutoOrient(tagged)
		if err != nil {
			t.Fatalf("orientation %d auto-orient: %v", orientation, err)
		}
		outMeta, err := ReadMetadata(oriented)
		if err != nil {
			t.Fatalf("orientation %d output metadata: %v", orientation, err)
		}
		if outMeta.Orientation == orientation {
			t.Fatalf("orientation %d tag survived auto-orient", orientation)
		}
		wantWidth, wantHeight := 30, 15
		if orientation >= 5 {
			wantWidth, wantHeight = 15, 30
		}
		if outMeta.Size.Width != wantWidth || outMeta.Size.Height != wantHeight {
			t.Fatalf("orientation %d output size = %dx%d, want %dx%d", orientation, outMeta.Size.Width, outMeta.Size.Height, wantWidth, wantHeight)
		}
	}
}

func TestThumbnailFitAndCrop(t *testing.T) {
	src := encodeTestPNG(t, 80, 40, false)
	out, err := Thumbnail(src, 20, 20, Options{Type: FormatJPEG})
	if err != nil {
		t.Fatalf("thumbnail fit: %v", err)
	}
	size, err := ReadSize(out)
	if err != nil {
		t.Fatalf("thumbnail size: %v", err)
	}
	if size.Width != 20 || size.Height != 10 {
		t.Fatalf("thumbnail fit size = %dx%d, want 20x10", size.Width, size.Height)
	}
	cropped, err := Thumbnail(src, 20, 20, Options{Type: FormatJPEG, Crop: true})
	if err != nil {
		t.Fatalf("thumbnail crop: %v", err)
	}
	cropSize, err := ReadSize(cropped)
	if err != nil {
		t.Fatalf("thumbnail crop size: %v", err)
	}
	if cropSize.Width != 20 || cropSize.Height != 20 {
		t.Fatalf("thumbnail crop size = %dx%d, want 20x20", cropSize.Width, cropSize.Height)
	}
}
