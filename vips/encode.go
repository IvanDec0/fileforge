package vips

/*
#include <stdlib.h>
#include "bridge.h"
*/
import "C"

import (
	"math"
	"strings"
	"unsafe"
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

func keepFlag(stripMetadata bool) C.int {
	if stripMetadata {
		return C.vipsx_keep_none()
	}
	return C.vipsx_keep_all()
}

// Transform applies the full decode-transform-encode pipeline to an opened
// image using opts and returns encoded bytes. The Image remains usable.
func (i *Image) Encode(opts Options) ([]byte, error) {
	source, err := i.native("encode")
	if err != nil {
		return nil, err
	}
	defer C.vipsx_unref(source)
	transformed, resolved, err := transformPipeline(source, i.format, opts)
	if err != nil {
		return nil, err
	}
	defer C.vipsx_unref(transformed)
	return encodeNative(transformed, i.format, resolved)
}

// Process is an alias for Encode kept for callers migrating from bimg.
func (i *Image) Process(opts Options) ([]byte, error) {
	return i.Encode(opts)
}

// Transform runs the decode/orientation/geometry/effects pipeline and returns
// a new lazily evaluated Image handle without encoding it.
func (i *Image) Transform(opts Options) (*Image, error) {
	source, err := i.native("transform")
	if err != nil {
		return nil, err
	}
	defer C.vipsx_unref(source)
	transformed, _, err := transformPipeline(source, i.format, opts)
	if err != nil {
		return nil, err
	}
	return newImage(transformed, i.format, i.loader), nil
}

func encodeNative(native *C.VipsImage, format Format, o Options) ([]byte, error) {
	o = applyDefaultOptions(o, format)
	if o.Type == FormatUnknown {
		return nil, &Error{Op: "encode", Message: "output format is unknown", Cause: ErrUnsupportedSave}
	}
	if !IsSaveSupported(o.Type) {
		return nil, &Error{Op: "encode", Message: "format " + o.Type.String() + " cannot be saved by this libvips build", Cause: ErrUnsupportedSave}
	}

	cur := C.vipsx_ref(native)
	defer func() {
		if cur != nil {
			C.vipsx_unref(cur)
		}
	}()
	swap := func(next *C.VipsImage) {
		if cur != nil {
			C.vipsx_unref(cur)
		}
		cur = next
	}
	replaceOp := func(op string, code C.int, out *C.VipsImage) error {
		if code != 0 {
			if out != nil {
				C.vipsx_unref(out)
			}
			return nativeError(op)
		}
		if out == nil {
			return &Error{Op: op, Message: "libvips returned no image"}
		}
		swap(out)
		return nil
	}

	// Remove the ICC profile when requested, on a copy so the opened Image is
	// not mutated for later encodes.
	if o.NoProfile {
		var out *C.VipsImage
		code := C.vipsx_copy_image(cur, &out)
		if err := replaceOp("remove profile", code, out); err != nil {
			return nil, err
		}
		C.vipsx_image_remove_profile(cur)
	}

	// Convert to the requested interpretation when libvips supports it.
	if C.vipsx_colourspace_supported(cur) != 0 {
		nativeInterp := interpretationToNative(o.Interpretation)
		if nativeInterp >= 0 {
			var out *C.VipsImage
			code := C.vipsx_colourspace(cur, &out, nativeInterp)
			if err := replaceOp("colourspace", code, out); err != nil {
				return nil, err
			}
		}
	}

	if o.OutputICC != "" && o.InputICC != "" {
		cOutput := C.CString(o.OutputICC)
		cInput := C.CString(o.InputICC)
		var out *C.VipsImage
		code := C.vipsx_icc_transform_explicit(cur, &out, cOutput, cInput)
		C.free(unsafe.Pointer(cOutput))
		C.free(unsafe.Pointer(cInput))
		if err := replaceOp("icc transform", code, out); err != nil {
			return nil, err
		}
	} else if o.OutputICC != "" && C.vipsx_image_has_profile(cur) != 0 {
		cOutput := C.CString(o.OutputICC)
		var out *C.VipsImage
		code := C.vipsx_icc_transform_embedded(cur, &out, cOutput)
		C.free(unsafe.Pointer(cOutput))
		if err := replaceOp("icc transform", code, out); err != nil {
			return nil, err
		}
	}

	keep := keepFlag(o.StripMetadata)
	quality := o.Quality
	if quality < 1 {
		quality = defaultQuality
	}
	if quality > 100 {
		quality = 100
	}
	compression := o.Compression
	if compression < 0 {
		compression = 0
	}
	if compression > 9 {
		compression = 9
	}

	var ptr unsafe.Pointer
	var length C.size_t
	var code C.int

	switch o.Type {
	case FormatJPEG:
		code = C.vipsx_save_jpeg(cur, &ptr, &length, keep, C.int(quality), C.int(boolToInt(o.Interlace)), 1)
	case FormatPNG:
		effort := clampInt(10-o.Speed, 1, 10)
		code = C.vipsx_save_png(cur, &ptr, &length, keep, C.int(compression), C.int(quality),
			C.int(boolToInt(o.Interlace)), C.int(boolToInt(o.Palette)), C.int(effort))
	case FormatWebP:
		effort := -1
		if o.Speed > 0 {
			effort = clampInt(7-o.Speed, 0, 6)
		}
		code = C.vipsx_save_webp(cur, &ptr, &length, keep, C.int(quality), C.int(boolToInt(o.Lossless)), C.int(effort))
	case FormatTIFF:
		code = C.vipsx_save_tiff(cur, &ptr, &length, keep, C.int(quality))
	case FormatGIF:
		code = C.vipsx_save_gif(cur, &ptr, &length, keep)
	case FormatHEIF:
		code = C.vipsx_save_heif(cur, &ptr, &length, keep, C.int(quality), C.int(boolToInt(o.Lossless)))
	case FormatAVIF:
		// Preserve bimg's deprecated libvips "speed" mapping: speed 0 is the
		// slowest/highest-effort encode and speed 8 is the fastest.
		effort := clampInt(9-o.Speed, 0, 9)
		code = C.vipsx_save_avif(cur, &ptr, &length, keep, C.int(quality), C.int(boolToInt(o.Lossless)), C.int(effort))
	case FormatJXL:
		effort := -1
		if o.Speed > 0 {
			effort = clampInt(11-o.Speed, 1, 10)
		}
		code = C.vipsx_save_jxl(cur, &ptr, &length, keep, C.int(quality), C.int(boolToInt(o.Lossless)), C.int(effort))
	case FormatQOI:
		code = C.vipsx_save_qoi(cur, &ptr, &length, keep)
	default:
		return nil, &Error{Op: "encode", Message: "format " + o.Type.String() + " cannot be saved by this libvips build", Cause: ErrUnsupportedSave}
	}
	if ptr != nil {
		defer C.vipsx_free(ptr)
	}
	if code != 0 {
		err := nativeError("encode " + o.Type.String())
		if strings.Contains(strings.ToLower(err.Error()), "unsupported") ||
			strings.Contains(strings.ToLower(err.Error()), "not supported") {
			return nil, &Error{Op: "encode " + o.Type.String(), Message: err.Error(), Cause: ErrUnsupportedSave}
		}
		return nil, err
	}
	if ptr == nil || length == 0 {
		return nil, &Error{Op: "encode " + o.Type.String(), Message: "libvips returned empty output"}
	}
	if length > C.size_t(math.MaxInt32) {
		return nil, &Error{Op: "encode " + o.Type.String(), Message: "encoded image is too large for Go memory"}
	}
	return C.GoBytes(ptr, C.int(length)), nil
}
