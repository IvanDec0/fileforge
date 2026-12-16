package engine

import (
	"bytes"
	"image"
	"image/color"
	"image/png"
	"sync"

	"fileforge-desktop/vips/internal/core"
	"fileforge-desktop/vips/internal/native"
)

type formatSupportState struct {
	load bool
	save bool
}

var supportCache sync.Map // map[core.Format]formatSupportState

var loaderOperationNames = map[core.Format]string{
	core.FormatJPEG:   "jpegload",
	core.FormatPNG:    "pngload",
	core.FormatWebP:   "webpload",
	core.FormatTIFF:   "tiffload",
	core.FormatGIF:    "gifload",
	core.FormatPDF:    "pdfload",
	core.FormatSVG:    "svgload",
	core.FormatHEIF:   "heifload",
	core.FormatAVIF:   "heifload",
	core.FormatJXL:    "jxlload",
	core.FormatQOI:    "qoiload",
	core.FormatBMP:    "magickload",
	core.FormatMagick: "magickload",
}

var saverOperationNames = map[core.Format]string{
	core.FormatJPEG:   "jpegsave",
	core.FormatPNG:    "pngsave",
	core.FormatWebP:   "webpsave",
	core.FormatTIFF:   "tiffsave",
	core.FormatGIF:    "gifsave",
	core.FormatHEIF:   "heifsave",
	core.FormatAVIF:   "heifsave",
	core.FormatJXL:    "jxlsave",
	core.FormatQOI:    "qoisave",
	core.FormatMagick: "magicksave",
}

func probeOperation(nickname string) bool {
	if nickname == "" {
		return false
	}
	return native.TypeFind("VipsOperation", nickname)
}

// FormatCapabilities reports whether the linked libvips build can load and
// save the format. Results are cached for the process lifetime.
func FormatCapabilities(f core.Format) (load bool, save bool) {
	if err := ensureInit(); err != nil {
		return false, false
	}
	if cached, ok := supportCache.Load(f); ok {
		state := cached.(formatSupportState)
		return state.load, state.save
	}
	state := formatSupportState{
		load: probeOperation(loaderOperationNames[f]),
		save: probeOperation(saverOperationNames[f]),
	}
	supportCache.Store(f, state)
	return state.load, state.save
}

// IsLoadSupported reports whether the format has a loader operation.
func IsLoadSupported(f core.Format) bool {
	load, _ := FormatCapabilities(f)
	return load
}

// IsSaveSupported reports whether the format has a saver operation. Format
// constraints (for example an AVIF encoder inside libheif) may still fail at
// encode time; use TrySaveSupport for a real encode probe if needed.
func IsSaveSupported(f core.Format) bool {
	_, save := FormatCapabilities(f)
	return save
}

// SupportedFormats returns formats loadable by this build.
func SupportedFormats() []core.Format {
	out := make([]core.Format, 0, len(loaderOperationNames))
	for _, f := range core.AllFormats() {
		if IsLoadSupported(f) {
			out = append(out, f)
		}
	}
	return out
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

// TrySaveSupport performs a tiny real encode to confirm the format works end to
// end (useful for AVIF encoders that may be missing inside libheif).
func TrySaveSupport(f core.Format) bool {
	if !IsSaveSupported(f) {
		return false
	}
	img, err := OpenBuffer(tinyPNGBytes(), core.WithFailOn(core.FailOnError))
	if err != nil {
		return false
	}
	defer img.Close()
	data, err := img.Encode(core.Options{Type: f, Quality: 50, Speed: 8, StripMetadata: true})
	return err == nil && len(data) > 0
}
