package vips

/*
#include <stdlib.h>
#include "bridge.h"
*/
import "C"

import (
	"math"
	"unsafe"
)

const (
	defaultQuality     = 75
	defaultCompression = 6
)

type nativePipeline struct {
	img *C.VipsImage
}

func (p *nativePipeline) replace(next *C.VipsImage) {
	if p.img != nil {
		C.vipsx_unref(p.img)
	}
	p.img = next
}

func (p *nativePipeline) close() {
	if p != nil && p.img != nil {
		C.vipsx_unref(p.img)
		p.img = nil
	}
}

func validateOptions(o Options) error {
	if o.Width < 0 || o.Height < 0 || o.AreaWidth < 0 || o.AreaHeight < 0 {
		return &Error{Op: "validate options", Message: "dimensions cannot be negative", Cause: ErrInvalidOption}
	}
	if o.Quality < 0 || o.Quality > 100 {
		return &Error{Op: "validate options", Message: "quality must be between 0 and 100", Cause: ErrInvalidOption}
	}
	if o.Compression < 0 || o.Compression > 9 {
		return &Error{Op: "validate options", Message: "compression must be between 0 and 9", Cause: ErrInvalidOption}
	}
	if o.RotateDegrees < -360 || o.RotateDegrees > 360 {
		return &Error{Op: "validate options", Message: "rotate degrees must be between -360 and 360", Cause: ErrInvalidOption}
	}
	if o.Rotate != 0 {
		normalized := int(o.Rotate) % 360
		if normalized < 0 {
			normalized += 360
		}
		if normalized%45 != 0 {
			return &Error{Op: "validate options", Message: "rotate must be a multiple of 45 degrees", Cause: ErrInvalidOption}
		}
	}
	limit := maxDimensionLimit()
	if limit > 0 {
		for name, value := range map[string]int{
			"width": o.Width, "height": o.Height,
			"areaWidth": o.AreaWidth, "areaHeight": o.AreaHeight,
		} {
			if value > limit {
				return &Error{Op: "validate options", Message: name + " exceeds configured maximum dimension", Cause: ErrDimensionTooLarge}
			}
		}
	}
	return nil
}

func applyDefaultOptions(o Options, format Format) Options {
	if o.Quality == 0 {
		o.Quality = defaultQuality
	}
	if o.Compression == 0 {
		o.Compression = defaultCompression
	}
	if o.Type == FormatUnknown {
		o.Type = format
	}
	if o.Interpretation == InterpretationUnspecified {
		o.Interpretation = InterpretationSRGB
	}
	if o.Palette {
		// Match libvips' historical default effort when palette quantisation
		// is requested, unless the caller explicitly picked another speed.
		if o.Speed == 0 {
			o.Speed = 3
		}
	}
	return o
}

func rotationForOrientation(orientation int) (rotate int, flip bool) {
	switch orientation {
	case 2:
		return 0, true
	case 3:
		return 180, false
	case 4:
		return 180, true
	case 5:
		return 90, true
	case 6:
		return 90, false
	case 7:
		return 270, true
	case 8:
		return 270, false
	default:
		return 0, false
	}
}

func roundFloat(value float64) int {
	if value < 0 {
		return int(math.Ceil(value - 0.5))
	}
	return int(math.Floor(value + 0.5))
}

func calculateShrink(factor float64, interpolator Interpolator) int {
	if factor <= 0 || math.IsNaN(factor) || math.IsInf(factor, 0) {
		return 1
	}
	var shrink float64
	windowSize := interpolatorWindowSize(interpolator)
	if factor >= 2 && windowSize > 3 {
		shrink = math.Floor(factor * 3.0 / windowSize)
	} else {
		shrink = math.Floor(factor)
	}
	if shrink < 1 {
		return 1
	}
	return int(shrink)
}

func interpolatorName(i Interpolator) string {
	if name, ok := interpolatorNames[i]; ok {
		return name
	}
	return "bicubic"
}

func interpolatorWindowSize(i Interpolator) float64 {
	cName := C.CString(interpolatorName(i))
	defer C.free(unsafe.Pointer(cName))
	return float64(C.vipsx_interpolator_window_size(cName))
}

func extendColor(o Options) (r, g, b float64) {
	if o.Background != nil {
		return float64(o.Background.R), float64(o.Background.G), float64(o.Background.B)
	}
	return 0, 0, 0
}

func calculateCrop(inWidth, inHeight, outWidth, outHeight int, gravity Gravity) (int, int) {
	left, top := 0, 0
	switch gravity {
	case GravityNorth:
		left = (inWidth - outWidth + 1) / 2
	case GravityEast:
		left = inWidth - outWidth
		top = (inHeight - outHeight + 1) / 2
	case GravitySouth:
		left = (inWidth - outWidth + 1) / 2
		top = inHeight - outHeight
	case GravityWest:
		top = (inHeight - outHeight + 1) / 2
	default:
		left = (inWidth - outWidth + 1) / 2
		top = (inHeight - outHeight + 1) / 2
	}
	return left, top
}

func imageDimensions(img *C.VipsImage) (int, int) {
	return int(C.vips_image_get_width(img)), int(C.vips_image_get_height(img))
}

func opRotate(p *nativePipeline, angle int) error {
	normalized := ((angle % 360) + 360) % 360
	if normalized == 0 {
		return nil
	}
	if normalized%90 != 0 {
		return opRotateDegrees(p, float64(normalized))
	}
	var out *C.VipsImage
	if code := C.vipsx_rot(p.img, &out, C.int(normalized)); code != 0 {
		return nativeError("rotate")
	}
	p.replace(out)
	return nil
}

func opRotateDegrees(p *nativePipeline, degrees float64) error {
	if degrees == 0 {
		return nil
	}
	var out *C.VipsImage
	if code := C.vipsx_rotate(p.img, &out, C.double(degrees)); code != 0 {
		return nativeError("rotate degrees")
	}
	p.replace(out)
	return nil
}

func opFlip(p *nativePipeline, direction Direction) error {
	var out *C.VipsImage
	if code := C.vipsx_flip(p.img, &out, C.int(direction)); code != 0 {
		return nativeError("flip")
	}
	p.replace(out)
	return nil
}

func opShrink(p *nativePipeline, shrink int) error {
	if shrink <= 1 {
		return nil
	}
	var out *C.VipsImage
	scale := C.double(shrink)
	if code := C.vipsx_shrink(p.img, &out, scale, scale); code != 0 {
		return nativeError("shrink")
	}
	p.replace(out)
	return nil
}

func opReduce(p *nativePipeline, hshrink, vshrink float64) error {
	var out *C.VipsImage
	if code := C.vipsx_reduce(p.img, &out, C.double(hshrink), C.double(vshrink)); code != 0 {
		return nativeError("reduce")
	}
	p.replace(out)
	return nil
}

func opAffine(p *nativePipeline, sx, sy float64, interpolator Interpolator, extend Extend) error {
	cName := C.CString(interpolatorName(interpolator))
	defer C.free(unsafe.Pointer(cName))
	var out *C.VipsImage
	ext := int(extend)
	if ext > int(ExtendBackground) {
		ext = int(ExtendBackground)
	}
	if code := C.vipsx_affine(p.img, &out, C.double(sx), 0, 0, C.double(sy), C.int(ext), cName); code != 0 {
		return nativeError("affine")
	}
	p.replace(out)
	return nil
}

func opZoom(p *nativePipeline, factor int) error {
	if factor <= 0 {
		return &Error{Op: "zoom", Message: "zoom factor must be positive", Cause: ErrInvalidOption}
	}
	var out *C.VipsImage
	if code := C.vipsx_zoom(p.img, &out, C.int(factor), C.int(factor)); code != 0 {
		return nativeError("zoom")
	}
	p.replace(out)
	return nil
}

func opExtract(p *nativePipeline, left, top, width, height int) error {
	if left < 0 {
		left = 0
	}
	if top < 0 {
		top = 0
	}
	var out *C.VipsImage
	if code := C.vipsx_extract_area(p.img, &out, C.int(left), C.int(top), C.int(width), C.int(height)); code != 0 {
		return nativeError("extract area")
	}
	p.replace(out)
	return nil
}

func opSmartCrop(p *nativePipeline, width, height int) error {
	var out *C.VipsImage
	if code := C.vipsx_smartcrop(p.img, &out, C.int(width), C.int(height), -1); code != 0 {
		return nativeError("smartcrop")
	}
	p.replace(out)
	return nil
}

func opEmbed(p *nativePipeline, left, top, width, height int, o Options) error {
	extend := int(o.Extend)
	if extend > int(ExtendBackground) {
		extend = int(ExtendBackground)
	}
	r, g, b := extendColor(o)
	var out *C.VipsImage
	if code := C.vipsx_embed(p.img, &out, C.int(left), C.int(top), C.int(width), C.int(height),
		C.int(extend), C.int(boolToInt(pHasAlpha(p.img))), C.double(r), C.double(g), C.double(b)); code != 0 {
		return nativeError("embed")
	}
	p.replace(out)
	return nil
}

func pHasAlpha(img *C.VipsImage) bool {
	return C.vipsx_image_has_alpha(img) != 0
}

func opFindTrim(p *nativePipeline, o Options) (left, top, width, height int, err error) {
	r, g, b := 0.0, 0.0, 0.0
	if o.Background != nil {
		r, g, b = float64(o.Background.R), float64(o.Background.G), float64(o.Background.B)
	}
	var cLeft, cTop, cWidth, cHeight C.int
	if code := C.vipsx_find_trim(p.img, &cLeft, &cTop, &cWidth, &cHeight,
		C.double(r), C.double(g), C.double(b), C.double(o.Threshold)); code != 0 {
		return 0, 0, 0, 0, nativeError("find trim")
	}
	return int(cLeft), int(cTop), int(cWidth), int(cHeight), nil
}

func opFlatten(p *nativePipeline, o Options) error {
	if o.Background == nil || *o.Background == ColorBlack || !pHasAlpha(p.img) {
		return nil
	}
	var out *C.VipsImage
	if code := C.vipsx_flatten(p.img, &out,
		C.double(o.Background.R), C.double(o.Background.G), C.double(o.Background.B)); code != 0 {
		return nativeError("flatten")
	}
	p.replace(out)
	return nil
}

func opGaussBlur(p *nativePipeline, blur GaussianBlur) error {
	if blur.Sigma <= 0 && blur.MinAmpl <= 0 {
		return nil
	}
	var out *C.VipsImage
	if code := C.vipsx_gaussblur(p.img, &out, C.double(blur.Sigma), C.double(blur.MinAmpl)); code != 0 {
		return nativeError("gaussian blur")
	}
	p.replace(out)
	return nil
}

func opSharpen(p *nativePipeline, sharpen Sharpen) error {
	if !((sharpen.Radius > 0 && sharpen.Y2 > 0) || sharpen.Y3 > 0) {
		return nil
	}
	var out *C.VipsImage
	if code := C.vipsx_sharpen(p.img, &out,
		C.int(sharpen.Radius), C.double(sharpen.X1), C.double(sharpen.Y2),
		C.double(sharpen.Y3), C.double(sharpen.M1), C.double(sharpen.M2)); code != 0 {
		return nativeError("sharpen")
	}
	p.replace(out)
	return nil
}

func opGamma(p *nativePipeline, exponent float64) error {
	if exponent <= 0 {
		return nil
	}
	var out *C.VipsImage
	if code := C.vipsx_gamma(p.img, &out, C.double(exponent)); code != 0 {
		return nativeError("gamma")
	}
	p.replace(out)
	return nil
}

func opBrightness(p *nativePipeline, offset float64) error {
	if offset == 0 {
		return nil
	}
	var out *C.VipsImage
	if code := C.vipsx_linear1(p.img, &out, 1.0, C.double(offset)); code != 0 {
		return nativeError("brightness")
	}
	p.replace(out)
	return nil
}

func opContrast(p *nativePipeline, contrast float64) error {
	if contrast <= 0 || contrast == 1 {
		return nil
	}
	var out *C.VipsImage
	if code := C.vipsx_linear1(p.img, &out, C.double(contrast), 0.0); code != 0 {
		return nativeError("contrast")
	}
	p.replace(out)
	return nil
}

func opInvert(p *nativePipeline) error {
	var out *C.VipsImage
	if code := C.vipsx_invert(p.img, &out); code != 0 {
		return nativeError("invert")
	}
	p.replace(out)
	return nil
}

func opNormalize(p *nativePipeline) error {
	var out *C.VipsImage
	if code := C.vipsx_hist_norm(p.img, &out); code != 0 {
		return nativeError("normalize")
	}
	p.replace(out)
	return nil
}

func shrinkOnLoad(source *C.VipsImage, format Format, factor float64, shrink int) (*C.VipsImage, float64, error) {
	if shrink < 2 {
		return nil, factor, &Error{Op: "shrink on load", Message: "only available for shrink >= 2", Cause: ErrInvalidOption}
	}
	loadShrink := 1
	switch {
	case shrink >= 8:
		factor /= 8
		loadShrink = 8
	case shrink >= 4:
		factor /= 4
		loadShrink = 4
	default:
		factor /= 2
		loadShrink = 2
	}
	options := "shrink=" + itoa(loadShrink)
	cOptions := C.CString(options)
	defer C.free(unsafe.Pointer(cOptions))
	loaded := C.vipsx_reload_buffer(source, cOptions)
	if loaded == nil {
		return nil, factor, nativeError("shrink on load")
	}
	return loaded, factor, nil
}

func extractOrEmbed(p *nativePipeline, o Options) error {
	inWidth, inHeight := imageDimensions(p.img)
	switch {
	case o.Gravity == GravitySmart || o.SmartCrop:
		if inWidth <= o.Width && inHeight <= o.Height {
			return nil
		}
		width := minInt(inWidth, o.Width)
		height := minInt(inHeight, o.Height)
		return opSmartCrop(p, width, height)
	case o.Crop:
		if inWidth <= o.Width && inHeight <= o.Height {
			return nil
		}
		width := minInt(inWidth, o.Width)
		height := minInt(inHeight, o.Height)
		left, top := calculateCrop(inWidth, inHeight, o.Width, o.Height, o.Gravity)
		if left < 0 {
			left = 0
		}
		if top < 0 {
			top = 0
		}
		return opExtract(p, left, top, width, height)
	case o.Embed:
		left := (o.Width - inWidth) / 2
		top := (o.Height - inHeight) / 2
		return opEmbed(p, left, top, o.Width, o.Height, o)
	case o.Trim:
		left, top, width, height, err := opFindTrim(p, o)
		if err != nil {
			return err
		}
		if width <= 0 || height <= 0 {
			return &Error{Op: "trim", Message: "trimmed area is empty", Cause: ErrInvalidOption}
		}
		return opExtract(p, left, top, width, height)
	case o.Top != 0 || o.Left != 0 || o.AreaWidth != 0 || o.AreaHeight != 0:
		areaWidth := o.AreaWidth
		areaHeight := o.AreaHeight
		if areaWidth == 0 {
			areaWidth = o.Width
		}
		if areaHeight == 0 {
			areaHeight = o.Height
		}
		if areaWidth == 0 || areaHeight == 0 {
			return &Error{Op: "extract area", Message: "extract area width/height params are required", Cause: ErrInvalidOption}
		}
		return opExtract(p, o.Left, o.Top, areaWidth, areaHeight)
	}
	return nil
}

func imageCalculations(o *Options, inWidth, inHeight int) float64 {
	factor := 1.0
	xfactor := float64(inWidth) / float64(o.Width)
	yfactor := float64(inHeight) / float64(o.Height)
	switch {
	case o.Width > 0 && o.Height > 0:
		if o.Crop {
			factor = math.Min(xfactor, yfactor)
		} else {
			factor = math.Max(xfactor, yfactor)
		}
	case o.Width > 0:
		if o.Crop {
			o.Height = inHeight
		} else {
			factor = xfactor
			o.Height = roundFloat(float64(inHeight) / factor)
		}
	case o.Height > 0:
		if o.Crop {
			o.Width = inWidth
		} else {
			factor = yfactor
			o.Width = roundFloat(float64(inWidth) / factor)
		}
	default:
		o.Width = inWidth
		o.Height = inHeight
	}
	return factor
}

func shouldTransformImage(o Options, inWidth, inHeight int) bool {
	return o.Force || (o.Width > 0 && o.Width != inWidth) ||
		(o.Height > 0 && o.Height != inHeight) || o.AreaWidth > 0 || o.AreaHeight > 0 ||
		o.Trim
}

// transformPipeline runs the decode-independent resize/orientation/effect
// pipeline and returns a new native image reference. The caller owns the
// result. The source reference is borrowed and never consumed.
func transformPipeline(source *C.VipsImage, format Format, opts Options) (*C.VipsImage, Options, error) {
	if err := validateOptions(opts); err != nil {
		return nil, opts, err
	}
	o := applyDefaultOptions(opts, format)
	p := &nativePipeline{img: C.vipsx_ref(source)}

	fail := func(err error) (*C.VipsImage, Options, error) {
		p.close()
		return nil, o, err
	}

	// Orientation and flips.
	rotate := int(o.Rotate)
	flip := o.Flip
	flop := o.Flop
	if !o.NoAutoRotate && rotate == 0 && o.RotateDegrees == 0 {
		orientation := exifInt(p.img, exifOrientation)
		if orientation == 0 {
			if metaOrientation := int(C.vipsx_image_get_orientation_meta(p.img)); metaOrientation > 1 {
				orientation = metaOrientation
			}
		}
		autoRotate, autoFlip := rotationForOrientation(orientation)
		if autoFlip {
			flip = true
		}
		if autoRotate > 0 {
			rotate = autoRotate
		}
	}
	geometryChanged := false
	if rotate != 0 {
		if err := opRotate(p, rotate); err != nil {
			return fail(err)
		}
		geometryChanged = true
	}
	if o.RotateDegrees != 0 {
		if err := opRotateDegrees(p, o.RotateDegrees); err != nil {
			return fail(err)
		}
		geometryChanged = true
	}
	if flip {
		if err := opFlip(p, DirectionHorizontal); err != nil {
			return fail(err)
		}
		geometryChanged = true
	}
	if flop {
		if err := opFlip(p, DirectionVertical); err != nil {
			return fail(err)
		}
		geometryChanged = true
	}
	if geometryChanged {
		removeField(p.img, "orientation")
		removeField(p.img, exifOrientation)
	}
	inWidth, inHeight := imageDimensions(p.img)

	if !o.Force && !o.Crop && !o.Embed && !o.Enlarge && rotate == 0 && o.RotateDegrees == 0 &&
		(o.Width > 0 || o.Height > 0) {
		o.Force = true
	}

	factor := imageCalculations(&o, inWidth, inHeight)
	shrink := calculateShrink(factor, o.Interpolator)
	residual := float64(shrink) / factor

	if !o.Enlarge && !o.Force {
		if inWidth < o.Width && inHeight < o.Height {
			factor = 1.0
			shrink = 1
			residual = 0
			o.Width = inWidth
			o.Height = inHeight
		}
	}

	// Shrink-on-load for JPEG and WebP when we still have the original buffer
	// and no orientation/flip transform invalidated the source pixels.
	if (format == FormatJPEG || format == FormatWebP) && shrink >= 2 && !geometryChanged &&
		C.vipsx_has_source_buffer(source) != 0 {
		if loaded, newFactor, err := shrinkOnLoad(source, format, factor, shrink); err == nil {
			p.replace(loaded)
			factor = math.Max(newFactor, 1.0)
			shrink = int(math.Floor(factor))
			residual = float64(shrink) / factor
		} else {
			// Shrink-on-load is an optimization; fall back to software shrink.
			clearNativeError()
		}
	}

	if o.Zoom != 0 {
		if err := opZoom(p, o.Zoom+1); err != nil {
			return fail(err)
		}
	}

	if shouldTransformImage(o, inWidth, inHeight) {
		if shrink > 1 {
			if err := opShrink(p, shrink); err != nil {
				return fail(err)
			}
			shrunkWidth, shrunkHeight := imageDimensions(p.img)
			residualX := float64(o.Width) / float64(shrunkWidth)
			residualY := float64(o.Height) / float64(shrunkHeight)
			if o.Crop {
				residual = math.Max(residualX, residualY)
			} else {
				residual = math.Min(residualX, residualY)
			}
		}
		residualX, residualY := residual, residual
		if o.Force {
			currentWidth, currentHeight := imageDimensions(p.img)
			residualX = float64(o.Width) / float64(currentWidth)
			residualY = float64(o.Height) / float64(currentHeight)
		}
		if o.Force || residual != 0 {
			if residualX < 1 && residualY < 1 {
				if err := opReduce(p, 1/residualX, 1/residualY); err != nil {
					return fail(err)
				}
			} else {
				if err := opAffine(p, residualX, residualY, o.Interpolator, o.Extend); err != nil {
					return fail(err)
				}
			}
		}
		if o.Force {
			o.Crop = false
			o.Embed = false
		}
		if err := extractOrEmbed(p, o); err != nil {
			return fail(err)
		}
	}

	// Effects.
	if err := opGaussBlur(p, o.GaussianBlur); err != nil {
		return fail(err)
	}
	if err := opSharpen(p, o.Sharpen); err != nil {
		return fail(err)
	}
	if o.Invert {
		if err := opInvert(p); err != nil {
			return fail(err)
		}
	}
	if o.Normalize {
		if err := opNormalize(p); err != nil {
			return fail(err)
		}
	}
	if err := opFlatten(p, o); err != nil {
		return fail(err)
	}
	if err := opGamma(p, o.Gamma); err != nil {
		return fail(err)
	}
	if err := opBrightness(p, o.Brightness); err != nil {
		return fail(err)
	}
	if err := opContrast(p, o.Contrast); err != nil {
		return fail(err)
	}

	result := p.img
	p.img = nil
	return result, o, nil
}
