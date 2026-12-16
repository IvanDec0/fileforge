package engine

import (
	"fileforge-desktop/vips/internal/core"
	"fileforge-desktop/vips/internal/native"
)

// Transform decodes, transforms and encodes an image buffer in one call.
func Transform(data []byte, opts core.Options, loadOpts ...core.LoadOption) ([]byte, error) {
	img, err := OpenBuffer(data, loadOpts...)
	if err != nil {
		return nil, err
	}
	defer img.Close()
	return img.Encode(opts)
}

// Convert re-encodes an image in the target format with default quality.
func Convert(data []byte, format core.Format, loadOpts ...core.LoadOption) ([]byte, error) {
	if format == core.FormatUnknown {
		return nil, core.NewError("convert", "target format is unknown", core.ErrInvalidOption)
	}
	return Transform(data, core.Options{Type: format}, loadOpts...)
}

// AutoOrient physically applies the EXIF orientation tag and re-encodes in the
// source format with default options (quality 75, metadata preserved except
// the now-stale orientation tag).
func AutoOrient(data []byte, loadOpts ...core.LoadOption) ([]byte, error) {
	return Transform(data, core.Options{}, loadOpts...)
}

// Extract crops a rectangle from an image buffer and encodes it with opts.
func Extract(data []byte, left, top, width, height int, opts core.Options, loadOpts ...core.LoadOption) ([]byte, error) {
	opts.Left = left
	opts.Top = top
	opts.AreaWidth = width
	opts.AreaHeight = height
	return Transform(data, opts, loadOpts...)
}

// AutoOrient returns a new image handle with the EXIF orientation physically
// applied and the orientation metadata cleared.
func (i *Image) AutoOrient() (*Image, error) {
	return i.Transform(core.Options{})
}

func interestingForOptions(opts core.Options) int {
	if opts.Gravity == core.GravitySmart || opts.SmartCrop {
		return 3 // VIPS_INTERESTING_ATTENTION
	}
	return 1 // VIPS_INTERESTING_CENTRE
}

// Thumbnail uses libvips' thumbnail pipeline, which leverages shrink-on-load
// and image shrink caches for fast large reductions. When opts.Crop is true
// (or Gravity is GravitySmart) the result fills the requested box; otherwise
// it fits within width x height preserving aspect ratio. Height 0 keeps the
// aspect ratio constrained by width alone.
func Thumbnail(data []byte, width, height int, opts core.Options, loadOpts ...core.LoadOption) ([]byte, error) {
	if len(data) == 0 {
		return nil, core.NewError("thumbnail", "", core.ErrEmptyInput)
	}
	if width <= 0 {
		return nil, core.NewError("thumbnail", "width must be positive", core.ErrInvalidOption)
	}
	if height < 0 {
		return nil, core.NewError("thumbnail", "height cannot be negative", core.ErrInvalidOption)
	}
	if err := validateOptions(opts); err != nil {
		return nil, err
	}
	if err := ensureInit(); err != nil {
		return nil, err
	}
	format := core.DetectFormat(data)
	loader := detectLoaderName(data)
	if loader == "" && format == core.FormatUnknown {
		return nil, core.NewError("thumbnail", "", core.ErrUnsupportedFormat)
	}
	cfg := buildLoaderOptions(loadOpts)
	optionString := loaderOptionString(cfg)
	crop := 0
	if opts.Crop || opts.Gravity == core.GravitySmart || opts.SmartCrop {
		crop = interestingForOptions(opts)
	}
	// Size: BOTH=0, UP=1, DOWN=2, FORCE=3. "down" avoids accidental upscaling
	// unless Enlarge is requested.
	size := 2 // VIPS_SIZE_DOWN
	if opts.Enlarge {
		size = 0 // VIPS_SIZE_BOTH
	}
	noRotate := opts.NoAutoRotate
	thumb, err := native.ThumbnailBuffer(data, width, height, size, crop, noRotate, optionString)
	if err != nil {
		if format != core.FormatUnknown && !IsLoadSupported(format) {
			return nil, core.NewError("thumbnail", "no loader available for format "+format.String(), core.ErrUnsupportedLoad)
		}
		return nil, err
	}
	defer thumb.Unref()
	if format == core.FormatUnknown {
		format = core.FormatFromLoaderName(loader)
	}
	resolved := applyDefaultOptions(opts, format)
	return encodeNative(thumb, format, resolved)
}

// ExtractArea extracts a rectangle from an open image handle.
func (i *Image) ExtractArea(left, top, width, height int) (*Image, error) {
	if width <= 0 || height <= 0 {
		return nil, core.NewError("extract area", "width and height must be positive", core.ErrInvalidOption)
	}
	return i.Transform(core.Options{Left: left, Top: top, AreaWidth: width, AreaHeight: height})
}

// Resize applies a simple contain/cover resize using the fast thumbnail path.
func Resize(data []byte, width, height int, opts core.Options, loadOpts ...core.LoadOption) ([]byte, error) {
	return Thumbnail(data, width, height, opts, loadOpts...)
}
