package wordml

import (
	"bytes"
	"encoding/binary"
	"image"
	_ "image/gif"
	_ "image/jpeg"
	_ "image/png"
	"path"
	"regexp"
	"strconv"
	"strings"

	"fileforge-desktop/docx/internal/core"
)

// SniffImageKind detects supported image media formats from magic bytes.
func SniffImageKind(data []byte, fallback string) core.ImageKind {
	switch {
	case len(data) >= 8 && bytes.Equal(data[:8], []byte{0x89, 'P', 'N', 'G', '\r', '\n', 0x1A, '\n'}):
		return core.ImagePNG
	case len(data) >= 3 && data[0] == 0xFF && data[1] == 0xD8 && data[2] == 0xFF:
		return core.ImageJPEG
	case len(data) >= 6 && (bytes.Equal(data[:6], []byte("GIF87a")) || bytes.Equal(data[:6], []byte("GIF89a"))):
		return core.ImageGIF
	case len(data) >= 12 && bytes.Equal(data[:4], []byte("RIFF")) && bytes.Equal(data[8:12], []byte("WEBP")):
		return core.ImageWebP
	case len(data) >= 2 && data[0] == 'B' && data[1] == 'M':
		return core.ImageBMP
	case len(data) >= 4 && (bytes.Equal(data[:4], []byte{'I', 'I', 0x2A, 0x00}) || bytes.Equal(data[:4], []byte{'M', 'M', 0x00, 0x2A})):
		return core.ImageTIFF
	case bytes.Contains(data[:minInt(len(data), 512)], []byte("<svg")):
		return core.ImageSVG
	}
	ext := strings.ToLower(strings.TrimPrefix(path.Ext(fallback), "."))
	switch ext {
	case "png":
		return core.ImagePNG
	case "jpg", "jpeg":
		return core.ImageJPEG
	case "gif":
		return core.ImageGIF
	case "webp":
		return core.ImageWebP
	case "bmp":
		return core.ImageBMP
	case "tif", "tiff":
		return core.ImageTIFF
	case "svg":
		return core.ImageSVG
	}
	fallback = strings.ToLower(fallback)
	switch {
	case strings.Contains(fallback, "png"):
		return core.ImagePNG
	case strings.Contains(fallback, "jpeg"), strings.Contains(fallback, "jpg"):
		return core.ImageJPEG
	case strings.Contains(fallback, "gif"):
		return core.ImageGIF
	case strings.Contains(fallback, "webp"):
		return core.ImageWebP
	case strings.Contains(fallback, "bmp"):
		return core.ImageBMP
	case strings.Contains(fallback, "tiff"):
		return core.ImageTIFF
	case strings.Contains(fallback, "svg"):
		return core.ImageSVG
	}
	return core.ImagePNG
}

// ImageDimensions returns pixel dimensions for PNG, JPEG, GIF, WebP, BMP,
// TIFF and SVG data without external dependencies.
func ImageDimensions(kind core.ImageKind, data []byte) (int, int, bool) {
	if kind == "" {
		kind = SniffImageKind(data, "")
	}
	if cfg, _, err := image.DecodeConfig(bytes.NewReader(data)); err == nil && cfg.Width > 0 && cfg.Height > 0 {
		return cfg.Width, cfg.Height, true
	}
	switch kind {
	case core.ImageWebP:
		return webpDimensions(data)
	case core.ImageBMP:
		return bmpDimensions(data)
	case core.ImageTIFF:
		return tiffDimensions(data)
	case core.ImageSVG:
		return svgDimensions(data)
	}
	return 0, 0, false
}

func webpDimensions(data []byte) (int, int, bool) {
	if len(data) < 30 || !bytes.Equal(data[:4], []byte("RIFF")) || !bytes.Equal(data[8:12], []byte("WEBP")) {
		return 0, 0, false
	}
	chunk := string(data[12:16])
	switch chunk {
	case "VP8X":
		if len(data) < 30 {
			return 0, 0, false
		}
		w := 1 + int(data[24]) + int(data[25])<<8 + int(data[26])<<16
		h := 1 + int(data[27]) + int(data[28])<<8 + int(data[29])<<16
		return w, h, true
	case "VP8 ":
		if len(data) < 30 {
			return 0, 0, false
		}
		idx := bytes.Index(data, []byte{0x9D, 0x01, 0x2A})
		if idx >= 0 && idx+7 <= len(data) {
			w := int(binary.LittleEndian.Uint16(data[idx+3:idx+5]) & 0x3FFF)
			h := int(binary.LittleEndian.Uint16(data[idx+5:idx+7]) & 0x3FFF)
			return w, h, true
		}
	case "VP8L":
		if len(data) < 25 || data[20] != 0x2F {
			return 0, 0, false
		}
		bits := binary.LittleEndian.Uint32(data[21:25])
		w := int(bits&0x3FFF) + 1
		h := int((bits>>14)&0x3FFF) + 1
		return w, h, true
	}
	return 0, 0, false
}

func bmpDimensions(data []byte) (int, int, bool) {
	if len(data) < 26 || data[0] != 'B' || data[1] != 'M' {
		return 0, 0, false
	}
	w := int(int32(binary.LittleEndian.Uint32(data[18:22])))
	h := int(int32(binary.LittleEndian.Uint32(data[22:26])))
	if h < 0 {
		h = -h
	}
	if w <= 0 || h <= 0 {
		return 0, 0, false
	}
	return w, h, true
}

func tiffDimensions(data []byte) (int, int, bool) {
	if len(data) < 8 {
		return 0, 0, false
	}
	var order binary.ByteOrder
	var offset uint32
	switch string(data[:2]) {
	case "II":
		order = binary.LittleEndian
		offset = binary.LittleEndian.Uint32(data[4:8])
	case "MM":
		order = binary.BigEndian
		offset = binary.BigEndian.Uint32(data[4:8])
	default:
		return 0, 0, false
	}
	if int(offset)+2 > len(data) {
		return 0, 0, false
	}
	entries := int(order.Uint16(data[offset : offset+2]))
	var width, height int
	for i := 0; i < entries; i++ {
		base := int(offset) + 2 + i*12
		if base+12 > len(data) {
			break
		}
		tag := order.Uint16(data[base : base+2])
		typ := order.Uint16(data[base+2 : base+4])
		count := order.Uint32(data[base+4 : base+8])
		valueBytes := data[base+8 : base+12]
		if typ == 3 && count >= 1 { // SHORT
			val := int(order.Uint16(valueBytes[:2]))
			if tag == 256 {
				width = val
			} else if tag == 257 {
				height = val
			}
		} else if typ == 4 && count >= 1 { // LONG
			val := int(order.Uint32(valueBytes))
			if tag == 256 {
				width = val
			} else if tag == 257 {
				height = val
			}
		}
	}
	if width > 0 && height > 0 {
		return width, height, true
	}
	return 0, 0, false
}

var svgLengthPattern = regexp.MustCompile(`(?i)(width|height)\s*=\s*["']\s*([0-9]+(?:\.[0-9]+)?)`)
var svgViewBoxPattern = regexp.MustCompile(`(?i)viewBox\s*=\s*["'][^"']*?\s([0-9]+(?:\.[0-9]+)?)\s+([0-9]+(?:\.[0-9]+)?)["']`)

func svgDimensions(data []byte) (int, int, bool) {
	head := data[:minInt(len(data), 4096)]
	width, height := 0.0, 0.0
	for _, match := range svgLengthPattern.FindAllSubmatch(head, -1) {
		value, _ := strconv.ParseFloat(string(match[2]), 64)
		if strings.EqualFold(string(match[1]), "width") {
			width = value
		} else {
			height = value
		}
	}
	if match := svgViewBoxPattern.FindSubmatch(head); match != nil && (width == 0 || height == 0) {
		if width == 0 {
			width, _ = strconv.ParseFloat(string(match[1]), 64)
		}
		if height == 0 {
			height, _ = strconv.ParseFloat(string(match[2]), 64)
		}
	}
	if width > 0 && height > 0 {
		return int(width + 0.5), int(height + 0.5), true
	}
	return 0, 0, false
}

func minInt(a, b int) int {
	if a < b {
		return a
	}
	return b
}
