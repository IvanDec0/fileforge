package engine

import (
	"strings"

	"fileforge-desktop/vips/internal/core"
	"fileforge-desktop/vips/internal/native"
)

func clampInt(value, low, high int) int {
	if value < low {
		return low
	}
	if value > high {
		return high
	}
	return value
}

func boolToInt(value bool) int {
	if value {
		return 1
	}
	return 0
}

func minInt(a, b int) int {
	if a < b {
		return a
	}
	return b
}

func maxInt(a, b int) int {
	if a > b {
		return a
	}
	return b
}

// Transform applies the full decode-transform-encode pipeline to an opened
// image using opts and returns encoded bytes. The Image remains usable.
func (i *Image) Encode(opts core.Options) ([]byte, error) {
	source, err := i.native("encode")
	if err != nil {
		return nil, err
	}
	defer source.Unref()
	transformed, resolved, err := transformPipeline(source, i.format, opts)
	if err != nil {
		return nil, err
	}
	defer transformed.Unref()
	return encodeNative(transformed, i.format, resolved)
}

// Process is an alias for Encode kept for callers migrating from bimg.
func (i *Image) Process(opts core.Options) ([]byte, error) {
	return i.Encode(opts)
}

// Transform runs the decode/orientation/geometry/effects pipeline and returns
// a new lazily evaluated Image without encoding it.
func (i *Image) Transform(opts core.Options) (*Image, error) {
	source, err := i.native("transform")
	if err != nil {
		return nil, err
	}
	defer source.Unref()
	transformed, _, err := transformPipeline(source, i.format, opts)
	if err != nil {
		return nil, err
	}
	return newImage(transformed, i.format, i.loader), nil
}

func encodeNative(img *native.Image, format core.Format, o core.Options) ([]byte, error) {
	o = applyDefaultOptions(o, format)
	if o.Type == core.FormatUnknown {
		return nil, core.NewError("encode", "output format is unknown", core.ErrUnsupportedSave)
	}
	if !IsSaveSupported(o.Type) {
		return nil, core.NewError("encode", "format "+o.Type.String()+" cannot be saved by this libvips build", core.ErrUnsupportedSave)
	}
	if img == nil {
		return nil, core.NewError("encode", "", core.ErrClosed)
	}
	cur := img.Ref()
	if cur == nil {
		return nil, core.NewError("encode", "", core.ErrClosed)
	}
	defer func() { cur.Unref() }()
	swap := func(next *native.Image) {
		cur.Unref()
		cur = next
	}

	// Remove the ICC profile when requested, on a copy so the opened Image is
	// not mutated for later encodes.
	if o.NoProfile {
		copied, err := cur.Copy()
		if err != nil {
			return nil, err
		}
		swap(copied)
		cur.RemoveProfile()
	}

	// Convert to the requested interpretation when libvips supports it.
	if cur.ColourspaceSupported() {
		nativeInterp := interpretationToNative(o.Interpretation)
		if nativeInterp >= 0 {
			next, err := cur.Colourspace(nativeInterp)
			if err != nil {
				return nil, err
			}
			swap(next)
		}
	}

	if o.OutputICC != "" && o.InputICC != "" {
		next, err := cur.IccTransformExplicit(o.OutputICC, o.InputICC)
		if err != nil {
			return nil, err
		}
		swap(next)
	} else if o.OutputICC != "" && cur.HasProfile() {
		next, err := cur.IccTransformEmbedded(o.OutputICC)
		if err != nil {
			return nil, err
		}
		swap(next)
	}

	quality := o.Quality
	if quality < 1 {
		quality = defaultQuality
	}
	if quality > 100 {
		quality = 100
	}
	compression := clampInt(o.Compression, 0, 9)
	strip := o.StripMetadata

	var data []byte
	var err error
	switch o.Type {
	case core.FormatJPEG:
		data, err = cur.SaveJPEG(quality, o.Interlace, strip)
	case core.FormatPNG:
		effort := clampInt(10-o.Speed, 1, 10)
		data, err = cur.SavePNG(compression, quality, o.Interlace, o.Palette, strip, effort)
	case core.FormatWebP:
		effort := -1
		if o.Speed > 0 {
			effort = clampInt(7-o.Speed, 0, 6)
		}
		data, err = cur.SaveWebP(quality, o.Lossless, strip, effort)
	case core.FormatTIFF:
		data, err = cur.SaveTIFF(quality, strip)
	case core.FormatGIF:
		data, err = cur.SaveGIF(strip)
	case core.FormatHEIF:
		data, err = cur.SaveHEIF(quality, o.Lossless, strip)
	case core.FormatAVIF:
		// Preserve bimg's deprecated libvips "speed" mapping: speed 0 is the
		// slowest/highest-effort encode and speed 8 is the fastest.
		effort := clampInt(9-o.Speed, 0, 9)
		data, err = cur.SaveAVIF(quality, o.Lossless, strip, effort)
	case core.FormatJXL:
		effort := -1
		if o.Speed > 0 {
			effort = clampInt(11-o.Speed, 1, 10)
		}
		data, err = cur.SaveJXL(quality, o.Lossless, strip, effort)
	case core.FormatQOI:
		data, err = cur.SaveQOI(strip)
	default:
		return nil, core.NewError("encode", "format "+o.Type.String()+" cannot be saved by this libvips build", core.ErrUnsupportedSave)
	}
	if err != nil {
		msg := strings.ToLower(err.Error())
		if strings.Contains(msg, "unsupported") || strings.Contains(msg, "not supported") {
			return nil, core.NewError("encode "+o.Type.String(), err.Error(), core.ErrUnsupportedSave)
		}
		return nil, err
	}
	if len(data) == 0 {
		return nil, core.NewError("encode "+o.Type.String(), "libvips returned empty output", nil)
	}
	return data, nil
}
