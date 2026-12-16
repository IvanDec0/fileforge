package engine

import (
	"math"

	"fileforge-desktop/vips/internal/core"
	"fileforge-desktop/vips/internal/native"
)

const (
	defaultQuality     = 75
	defaultCompression = 6
)

type nativePipeline struct {
	img *native.Image
}

func (p *nativePipeline) replace(next *native.Image) {
	if p.img != nil {
		p.img.Unref()
	}
	p.img = next
}

func (p *nativePipeline) close() {
	if p == nil || p.img == nil {
		return
	}
	p.img.Unref()
	p.img = nil
}

func (p *nativePipeline) step(fn func(*native.Image) (*native.Image, error)) error {
	next, err := fn(p.img)
	if err != nil {
		return err
	}
	if next == nil {
		return core.NewError("pipeline", "libvips returned no image", nil)
	}
	p.replace(next)
	return nil
}

func validateOptions(o core.Options) error {
	if o.Width < 0 || o.Height < 0 || o.AreaWidth < 0 || o.AreaHeight < 0 {
		return core.NewError("validate options", "dimensions cannot be negative", core.ErrInvalidOption)
	}
	if o.Quality < 0 || o.Quality > 100 {
		return core.NewError("validate options", "quality must be between 0 and 100", core.ErrInvalidOption)
	}
	if o.Compression < 0 || o.Compression > 9 {
		return core.NewError("validate options", "compression must be between 0 and 9", core.ErrInvalidOption)
	}
	if o.RotateDegrees < -360 || o.RotateDegrees > 360 {
		return core.NewError("validate options", "rotate degrees must be between -360 and 360", core.ErrInvalidOption)
	}
	if o.Rotate != 0 {
		normalized := int(o.Rotate) % 360
		if normalized < 0 {
			normalized += 360
		}
		if normalized%45 != 0 {
			return core.NewError("validate options", "rotate must be a multiple of 45 degrees", core.ErrInvalidOption)
		}
	}
	limit := maxDimensionLimit()
	if limit > 0 {
		for name, value := range map[string]int{
			"width": o.Width, "height": o.Height,
			"areaWidth": o.AreaWidth, "areaHeight": o.AreaHeight,
		} {
			if value > limit {
				return core.NewError("validate options", name+" exceeds configured maximum dimension", core.ErrDimensionTooLarge)
			}
		}
	}
	return nil
}

func applyDefaultOptions(o core.Options, format core.Format) core.Options {
	if o.Quality == 0 {
		o.Quality = defaultQuality
	}
	if o.Compression == 0 {
		o.Compression = defaultCompression
	}
	if o.Type == core.FormatUnknown {
		o.Type = format
	}
	if o.Interpretation == core.InterpretationUnspecified {
		o.Interpretation = core.InterpretationSRGB
	}
	if o.Palette && o.Speed == 0 {
		// Match libvips' historical default effort when palette quantisation
		// is requested, unless the caller explicitly picked another speed.
		o.Speed = 3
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

func calculateShrink(factor float64, interpolator core.Interpolator) int {
	if factor <= 0 || math.IsNaN(factor) || math.IsInf(factor, 0) {
		return 1
	}
	var shrink float64
	windowSize := native.InterpolatorWindowSize(interpolatorName(interpolator))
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

func interpolatorName(i core.Interpolator) string {
	name := i.String()
	if name == "" || name == "bicubic" {
		if i == core.InterpolatorBicubic {
			return "bicubic"
		}
	}
	switch i {
	case core.InterpolatorBilinear:
		return "bilinear"
	case core.InterpolatorNohalo:
		return "nohalo"
	case core.InterpolatorNearest:
		return "nearest"
	case core.InterpolatorLanczos2:
		return "lanczos2"
	case core.InterpolatorLanczos3:
		return "lanczos3"
	case core.InterpolatorLBB:
		return "lbb"
	default:
		return "bicubic"
	}
}

func extendColor(o core.Options) (r, g, b float64) {
	if o.Background != nil {
		return float64(o.Background.R), float64(o.Background.G), float64(o.Background.B)
	}
	return 0, 0, 0
}

func calculateCrop(inWidth, inHeight, outWidth, outHeight int, gravity core.Gravity) (int, int) {
	left, top := 0, 0
	switch gravity {
	case core.GravityNorth:
		left = (inWidth - outWidth + 1) / 2
	case core.GravityEast:
		left = inWidth - outWidth
		top = (inHeight - outHeight + 1) / 2
	case core.GravitySouth:
		left = (inWidth - outWidth + 1) / 2
		top = inHeight - outHeight
	case core.GravityWest:
		top = (inHeight - outHeight + 1) / 2
	default:
		left = (inWidth - outWidth + 1) / 2
		top = (inHeight - outHeight + 1) / 2
	}
	return left, top
}

func imageDimensions(img *native.Image) (int, int) {
	if img == nil {
		return 0, 0
	}
	return img.Width(), img.Height()
}

func opRotate(p *nativePipeline, angle int) error {
	normalized := ((angle % 360) + 360) % 360
	if normalized == 0 {
		return nil
	}
	if normalized%90 != 0 {
		return opRotateDegrees(p, float64(normalized))
	}
	return p.step(func(img *native.Image) (*native.Image, error) {
		return img.Rotate(normalized)
	})
}

func opRotateDegrees(p *nativePipeline, degrees float64) error {
	if degrees == 0 {
		return nil
	}
	return p.step(func(img *native.Image) (*native.Image, error) {
		return img.RotateDegrees(degrees)
	})
}

func opFlip(p *nativePipeline, direction core.Direction) error {
	return p.step(func(img *native.Image) (*native.Image, error) {
		return img.Flip(int(direction))
	})
}

func opShrink(p *nativePipeline, shrink int) error {
	if shrink <= 1 {
		return nil
	}
	scale := float64(shrink)
	return p.step(func(img *native.Image) (*native.Image, error) {
		return img.Shrink(scale, scale)
	})
}

func opReduce(p *nativePipeline, hshrink, vshrink float64) error {
	return p.step(func(img *native.Image) (*native.Image, error) {
		return img.Reduce(hshrink, vshrink)
	})
}

func opAffine(p *nativePipeline, sx, sy float64, interpolator core.Interpolator, extend core.Extend) error {
	ext := int(extend)
	if ext > int(core.ExtendBackground) {
		ext = int(core.ExtendBackground)
	}
	name := interpolatorName(interpolator)
	return p.step(func(img *native.Image) (*native.Image, error) {
		return img.Affine(sx, sy, ext, name)
	})
}

func opZoom(p *nativePipeline, factor int) error {
	if factor <= 0 {
		return core.NewError("zoom", "zoom factor must be positive", core.ErrInvalidOption)
	}
	return p.step(func(img *native.Image) (*native.Image, error) {
		return img.Zoom(factor)
	})
}

func opExtract(p *nativePipeline, left, top, width, height int) error {
	if left < 0 {
		left = 0
	}
	if top < 0 {
		top = 0
	}
	return p.step(func(img *native.Image) (*native.Image, error) {
		return img.ExtractArea(left, top, width, height)
	})
}

func opSmartCrop(p *nativePipeline, width, height int) error {
	return p.step(func(img *native.Image) (*native.Image, error) {
		return img.SmartCrop(width, height)
	})
}

func opEmbed(p *nativePipeline, left, top, width, height int, o core.Options) error {
	extend := int(o.Extend)
	if extend > int(core.ExtendBackground) {
		extend = int(core.ExtendBackground)
	}
	r, g, b := extendColor(o)
	alpha := 0
	if p.img != nil && p.img.HasAlpha() {
		alpha = 1
	}
	return p.step(func(img *native.Image) (*native.Image, error) {
		return img.Embed(left, top, width, height, extend, alpha, r, g, b)
	})
}

func opFindTrim(p *nativePipeline, o core.Options) (left, top, width, height int, err error) {
	r, g, b := 0.0, 0.0, 0.0
	if o.Background != nil {
		r, g, b = float64(o.Background.R), float64(o.Background.G), float64(o.Background.B)
	}
	return p.img.TrimBounds(r, g, b, o.Threshold)
}

func opFlatten(p *nativePipeline, o core.Options) error {
	if o.Background == nil || *o.Background == core.ColorBlack || p.img == nil || !p.img.HasAlpha() {
		return nil
	}
	return p.step(func(img *native.Image) (*native.Image, error) {
		return img.Flatten(float64(o.Background.R), float64(o.Background.G), float64(o.Background.B))
	})
}

func opGaussBlur(p *nativePipeline, blur core.GaussianBlur) error {
	if blur.Sigma <= 0 && blur.MinAmpl <= 0 {
		return nil
	}
	return p.step(func(img *native.Image) (*native.Image, error) {
		return img.GaussBlur(blur.Sigma, blur.MinAmpl)
	})
}

func opSharpen(p *nativePipeline, sharpen core.Sharpen) error {
	if !((sharpen.Radius > 0 && sharpen.Y2 > 0) || sharpen.Y3 > 0) {
		return nil
	}
	return p.step(func(img *native.Image) (*native.Image, error) {
		return img.Sharpen(sharpen.Radius, sharpen.X1, sharpen.Y2, sharpen.Y3, sharpen.M1, sharpen.M2)
	})
}

func opGamma(p *nativePipeline, exponent float64) error {
	if exponent <= 0 {
		return nil
	}
	return p.step(func(img *native.Image) (*native.Image, error) {
		return img.Gamma(exponent)
	})
}

func opBrightness(p *nativePipeline, offset float64) error {
	if offset == 0 {
		return nil
	}
	return p.step(func(img *native.Image) (*native.Image, error) {
		return img.Linear1(1.0, offset)
	})
}

func opContrast(p *nativePipeline, contrast float64) error {
	if contrast <= 0 || contrast == 1 {
		return nil
	}
	return p.step(func(img *native.Image) (*native.Image, error) {
		return img.Linear1(contrast, 0.0)
	})
}

func opInvert(p *nativePipeline) error {
	return p.step(func(img *native.Image) (*native.Image, error) {
		return img.Invert()
	})
}

func opNormalize(p *nativePipeline) error {
	return p.step(func(img *native.Image) (*native.Image, error) {
		return img.HistNorm()
	})
}

func shrinkOnLoad(source *native.Image, factor float64, shrink int) (*native.Image, float64, error) {
	if shrink < 2 {
		return nil, factor, core.NewError("shrink on load", "only available for shrink >= 2", core.ErrInvalidOption)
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
	loaded, err := source.ReloadBuffer("shrink=" + itoa(loadShrink))
	if err != nil {
		return nil, factor, err
	}
	return loaded, factor, nil
}

func extractOrEmbed(p *nativePipeline, o core.Options) error {
	inWidth, inHeight := imageDimensions(p.img)
	switch {
	case o.Gravity == core.GravitySmart || o.SmartCrop:
		if inWidth <= o.Width && inHeight <= o.Height {
			return nil
		}
		return opSmartCrop(p, minInt(inWidth, o.Width), minInt(inHeight, o.Height))
	case o.Crop:
		if inWidth <= o.Width && inHeight <= o.Height {
			return nil
		}
		left, top := calculateCrop(inWidth, inHeight, o.Width, o.Height, o.Gravity)
		if left < 0 {
			left = 0
		}
		if top < 0 {
			top = 0
		}
		return opExtract(p, left, top, minInt(inWidth, o.Width), minInt(inHeight, o.Height))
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
			return core.NewError("trim", "trimmed area is empty", core.ErrInvalidOption)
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
			return core.NewError("extract area", "extract area width/height params are required", core.ErrInvalidOption)
		}
		return opExtract(p, o.Left, o.Top, areaWidth, areaHeight)
	}
	return nil
}

func imageCalculations(o *core.Options, inWidth, inHeight int) float64 {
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

func shouldTransformImage(o core.Options, inWidth, inHeight int) bool {
	return o.Force || (o.Width > 0 && o.Width != inWidth) ||
		(o.Height > 0 && o.Height != inHeight) || o.AreaWidth > 0 || o.AreaHeight > 0 ||
		o.Trim
}

// transformPipeline runs the decode-independent resize/orientation/effect
// pipeline and returns a new native image reference. The caller owns the
// result. The source reference is borrowed and never consumed.
func transformPipeline(source *native.Image, format core.Format, opts core.Options) (*native.Image, core.Options, error) {
	if err := validateOptions(opts); err != nil {
		return nil, opts, err
	}
	o := applyDefaultOptions(opts, format)
	if source == nil {
		return nil, o, core.NewError("transform", "", core.ErrClosed)
	}
	p := &nativePipeline{img: source.Ref()}
	if p.img == nil {
		return nil, o, core.NewError("transform", "", core.ErrClosed)
	}
	fail := func(err error) (*native.Image, core.Options, error) {
		p.close()
		return nil, o, err
	}

	rotate := int(o.Rotate)
	flip := o.Flip
	flop := o.Flop
	if !o.NoAutoRotate && rotate == 0 && o.RotateDegrees == 0 {
		orientation := exifInt(p.img, exifOrientation)
		if orientation == 0 {
			if metaOrientation := p.img.OrientationMeta(); metaOrientation > 1 {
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
		if err := opFlip(p, core.DirectionHorizontal); err != nil {
			return fail(err)
		}
		geometryChanged = true
	}
	if flop {
		if err := opFlip(p, core.DirectionVertical); err != nil {
			return fail(err)
		}
		geometryChanged = true
	}
	if geometryChanged {
		p.img.RemoveField("orientation")
		p.img.RemoveField(exifOrientation)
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
	if (format == core.FormatJPEG || format == core.FormatWebP) && shrink >= 2 && !geometryChanged &&
		source.HasSourceBuffer() {
		if loaded, newFactor, err := shrinkOnLoad(source, factor, shrink); err == nil {
			p.replace(loaded)
			factor = math.Max(newFactor, 1.0)
			shrink = int(math.Floor(factor))
			residual = float64(shrink) / factor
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
