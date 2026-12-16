package vips

import (
	"bytes"
	"encoding/binary"
	"image"
	"image/color"
	"image/png"
	"regexp"
	"strings"
	"unicode/utf8"
)

var (
	htmlCommentRE = regexp.MustCompile(`(?i)<!--([\s\S]*?)-->`)
	svgRE         = regexp.MustCompile(`(?i)^\s*(?:<\?xml[^>]*>\s*)?(?:<!doctype\s+svg[^>]*>\s*)?<svg[\s>][\s\S]*</svg>\s*$`)
)

// IsSVG reports whether data looks like a textual SVG document.
func IsSVG(data []byte) bool {
	if len(data) < 4 || isBinaryPrefix(data) {
		return false
	}
	cleaned := htmlCommentRE.ReplaceAll(data, nil)
	return svgRE.Match(cleaned)
}

func isBinaryPrefix(data []byte) bool {
	limit := len(data)
	if limit > 24 {
		limit = 24
	}
	if limit < 24 {
		return false
	}
	for index := 0; index < limit; index++ {
		if data[index] == 0 {
			return true
		}
		r, size := utf8.DecodeRune(data[index:limit])
		if r == utf8.RuneError && size == 1 {
			return true
		}
		if r < 9 || (r > 13 && r < 32) {
			return true
		}
	}
	return false
}

// DetectFormat sniffs the container format from magic bytes. It works without
// initializing libvips and never inspects pixels.
func DetectFormat(data []byte) Format {
	if len(data) == 0 {
		return FormatUnknown
	}
	if len(data) >= 3 && data[0] == 0xFF && data[1] == 0xD8 && data[2] == 0xFF {
		return FormatJPEG
	}
	if len(data) >= 4 && bytes.Equal(data[:4], []byte{0x89, 'P', 'N', 'G'}) {
		return FormatPNG
	}
	if len(data) >= 4 && data[0] == 'G' && data[1] == 'I' && data[2] == 'F' && data[3] == '8' {
		return FormatGIF
	}
	if len(data) >= 4 && ((data[0] == 'I' && data[1] == 'I' && data[2] == 0x2A && data[3] == 0x00) ||
		(data[0] == 'M' && data[1] == 'M' && data[2] == 0x00 && data[3] == 0x2A)) {
		return FormatTIFF
	}
	if len(data) >= 5 && bytes.Equal(data[:5], []byte("%PDF-")) {
		return FormatPDF
	}
	if len(data) >= 12 && bytes.Equal(data[:4], []byte("RIFF")) && bytes.Equal(data[8:12], []byte("WEBP")) {
		return FormatWebP
	}
	if len(data) >= 4 && bytes.Equal(data[:4], []byte("qoif")) {
		return FormatQOI
	}
	if len(data) >= 14 && data[0] == 'B' && data[1] == 'M' {
		return FormatBMP
	}
	if len(data) >= 2 && data[0] == 0xFF && data[1] == 0x0A {
		return FormatJXL
	}
	if len(data) >= 12 && bytes.Equal(data[:12], []byte{0x00, 0x00, 0x00, 0x0C, 'J', 'X', 'L', ' ', 0x0D, 0x0A, 0x87, 0x0A}) {
		return FormatJXL
	}
	if detected, ok := detectISOBlockFormat(data); ok {
		return detected
	}
	if IsSVG(data) {
		return FormatSVG
	}
	return FormatUnknown
}

func detectISOBlockFormat(data []byte) (Format, bool) {
	if len(data) < 12 || !bytes.Equal(data[4:8], []byte("ftyp")) {
		return FormatUnknown, false
	}
	boxSize := int(binary.BigEndian.Uint32(data[:4]))
	if boxSize < 12 || boxSize > len(data) {
		boxSize = len(data)
	}
	major := string(data[8:12])
	if format, ok := isoBrandFormat(major); ok {
		return format, true
	}
	foundHEIF := false
	for offset := 16; offset+4 <= boxSize; offset += 4 {
		if format, ok := isoBrandFormat(string(data[offset : offset+4])); ok {
			if format == FormatAVIF {
				return FormatAVIF, true
			}
			if format == FormatHEIF {
				foundHEIF = true
			}
		}
	}
	if foundHEIF {
		return FormatHEIF, true
	}
	return FormatUnknown, false
}

func isoBrandFormat(brand string) (Format, bool) {
	switch brand {
	case "avif", "avis":
		return FormatAVIF, true
	case "heic", "heix", "hevc", "hevx", "heim", "heis", "hevm", "hevs", "mif1", "msf1":
		return FormatHEIF, true
	default:
		return FormatUnknown, false
	}
}

// DetectFormatName returns the lowercase name of the sniffed format.
func DetectFormatName(data []byte) string {
	return DetectFormat(data).String()
}

// FormatFromLoaderName maps a libvips loader operation name to a Format.
func FormatFromLoaderName(name string) Format {
	name = strings.ToLower(strings.TrimSpace(name))
	switch {
	case strings.HasPrefix(name, "jpegload"):
		return FormatJPEG
	case strings.HasPrefix(name, "pngload"):
		return FormatPNG
	case strings.HasPrefix(name, "webpload"):
		return FormatWebP
	case strings.HasPrefix(name, "tiffload"):
		return FormatTIFF
	case strings.HasPrefix(name, "gifload"):
		return FormatGIF
	case strings.HasPrefix(name, "pdfload"):
		return FormatPDF
	case strings.HasPrefix(name, "svgload"):
		return FormatSVG
	case strings.HasPrefix(name, "heifload"):
		return FormatHEIF
	case strings.HasPrefix(name, "jxlload"):
		return FormatJXL
	case strings.HasPrefix(name, "qoiload"):
		return FormatQOI
	case strings.HasPrefix(name, "magickload"):
		return FormatMagick
	default:
		return FormatUnknown
	}
}

// FormatFromExtension resolves a filename or extension with or without a dot.
func FormatFromExtension(value string) (Format, bool) {
	name := strings.TrimSpace(strings.ToLower(value))
	if idx := strings.LastIndexByte(name, '.'); idx >= 0 {
		name = name[idx+1:]
	}
	switch name {
	case "jpg", "jpeg", "jpe", "jfif":
		return FormatJPEG, true
	case "png":
		return FormatPNG, true
	case "webp":
		return FormatWebP, true
	case "tif", "tiff":
		return FormatTIFF, true
	case "gif":
		return FormatGIF, true
	case "pdf":
		return FormatPDF, true
	case "svg":
		return FormatSVG, true
	case "heic", "heif", "heix", "hevc", "hevx":
		return FormatHEIF, true
	case "avif":
		return FormatAVIF, true
	case "jxl":
		return FormatJXL, true
	case "qoi":
		return FormatQOI, true
	case "bmp", "dib":
		return FormatBMP, true
	default:
		return FormatUnknown, false
	}
}

func tinyPNGBytes() []byte {
	img := image.NewNRGBA(image.Rect(0, 0, 2, 2))
	for y := 0; y < 2; y++ {
		for x := 0; x < 2; x++ {
			img.SetNRGBA(x, y, color.NRGBA{R: 40, G: 120, B: 200, A: 255})
		}
	}
	var buf bytes.Buffer
	_ = png.Encode(&buf, img)
	return buf.Bytes()
}
