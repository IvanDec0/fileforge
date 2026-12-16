package vips

/*
#include <stdlib.h>
#include "bridge.h"
*/
import "C"

import (
	"unsafe"
)

// Transform decodes, transforms and encodes an image buffer in one call.
func Transform(data []byte, opts Options, loadOpts ...LoadOption) ([]byte, error) {
	img, err := OpenBuffer(data, loadOpts...)
	if err != nil {
		return nil, err
	}
	defer img.Close()
	return img.Encode(opts)
}

// Convert re-encodes an image in the target format with default quality.
func Convert(data []byte, format Format, loadOpts ...LoadOption) ([]byte, error) {
	if format == FormatUnknown {
		return nil, &Error{Op: "convert", Message: "target format is unknown", Cause: ErrInvalidOption}
	}
	return Transform(data, Options{Type: format}, loadOpts...)
}

// AutoOrient physically applies the EXIF orientation tag and re-encodes in the
// source format with default options (quality 75, metadata preserved except
// the now-stale orientation tag).
func AutoOrient(data []byte, loadOpts ...LoadOption) ([]byte, error) {
	return Transform(data, Options{}, loadOpts...)
}

// Extract crops a rectangle from an image buffer and encodes it with opts.
func Extract(data []byte, left, top, width, height int, opts Options, loadOpts ...LoadOption) ([]byte, error) {
	opts.Left = left
	opts.Top = top
	opts.AreaWidth = width
	opts.AreaHeight = height
	return Transform(data, opts, loadOpts...)
}

// Image.AutoOrient returns a new image handle with the EXIF orientation
// physically applied and the orientation metadata cleared.
func (i *Image) AutoOrient() (*Image, error) {
	return i.Transform(Options{})
}

func interestingForOptions(opts Options) int {
	if opts.Gravity == GravitySmart || opts.SmartCrop {
		return 3 // VIPS_INTERESTING_ATTENTION
	}
	return 1 // VIPS_INTERESTING_CENTRE
}

// Thumbnail uses libvips' thumbnail pipeline, which leverages shrink-on-load
// and image shrink caches for fast large reductions. When opts.Crop is true
// (or Gravity is GravitySmart) the result fills the requested box; otherwise
// it fits within width x height preserving aspect ratio. Height 0 keeps the
// aspect ratio constrained by width alone.
func Thumbnail(data []byte, width, height int, opts Options, loadOpts ...LoadOption) ([]byte, error) {
	if len(data) == 0 {
		return nil, &Error{Op: "thumbnail", Cause: ErrEmptyInput}
	}
	if width <= 0 {
		return nil, &Error{Op: "thumbnail", Message: "width must be positive", Cause: ErrInvalidOption}
	}
	if height < 0 {
		return nil, &Error{Op: "thumbnail", Message: "height cannot be negative", Cause: ErrInvalidOption}
	}
	if err := validateOptions(opts); err != nil {
		return nil, err
	}
	if err := ensureInit(); err != nil {
		return nil, err
	}
	format := DetectFormat(data)
	loader := detectLoaderName(data)
	if loader == "" && format == FormatUnknown {
		return nil, &Error{Op: "thumbnail", Cause: ErrUnsupportedFormat}
	}
	cfg := buildLoaderOptions(loadOpts)
	optionString := loaderOptionString(cfg)
	var cOptions *C.char
	if optionString != "" {
		cOptions = C.CString(optionString)
		defer C.free(unsafe.Pointer(cOptions))
	}
	crop := 0
	if opts.Crop || opts.Gravity == GravitySmart || opts.SmartCrop {
		crop = interestingForOptions(opts)
	}
	// Size: BOTH=0, UP=1, DOWN=2, FORCE=3. "down" avoids accidental upscaling
	// unless Enlarge is requested.
	size := 2 // VIPS_SIZE_DOWN
	if opts.Enlarge {
		size = 0 // VIPS_SIZE_BOTH
	}
	noRotate := 0
	if opts.NoAutoRotate {
		noRotate = 1
	}
	var thumb *C.VipsImage
	var code C.int
	if height > 0 {
		code = C.vipsx_thumbnail_buffer(unsafe.Pointer(&data[0]), C.size_t(len(data)), &thumb,
			C.int(width), C.int(height), C.int(size), C.int(crop), C.int(noRotate), cOptions)
	} else {
		// Pass height 0 to the bridge: width-only thumbnail.
		code = C.vipsx_thumbnail_buffer(unsafe.Pointer(&data[0]), C.size_t(len(data)), &thumb,
			C.int(width), 0, C.int(size), C.int(crop), C.int(noRotate), cOptions)
	}
	if code != 0 {
		err := nativeError("thumbnail")
		if format != FormatUnknown && !IsLoadSupported(format) {
			return nil, &Error{Op: "thumbnail", Message: "no loader available for format " + format.String(), Cause: ErrUnsupportedLoad}
		}
		return nil, err
	}
	defer C.vipsx_unref(thumb)
	if format == FormatUnknown {
		format = FormatFromLoaderName(loader)
	}
	resolved := applyDefaultOptions(opts, format)
	return encodeNative(thumb, format, resolved)
}

// ExtractArea extracts a rectangle from an open image handle.
func (i *Image) ExtractArea(left, top, width, height int) (*Image, error) {
	if width <= 0 || height <= 0 {
		return nil, &Error{Op: "extract area", Message: "width and height must be positive", Cause: ErrInvalidOption}
	}
	return i.Transform(Options{Left: left, Top: top, AreaWidth: width, AreaHeight: height})
}

// Resize applies a simple contain/cover resize using the fast thumbnail path.
func Resize(data []byte, width, height int, opts Options, loadOpts ...LoadOption) ([]byte, error) {
	return Thumbnail(data, width, height, opts, loadOpts...)
}
