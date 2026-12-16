package vips

import "fileforge-desktop/vips/internal/core"

// Domain types live in an internal package so the public facade and the
// execution engine share one definition without import cycles. Aliases keep
// the exported API compact and fully documented at the package level.

// Format identifies an image container format.
type Format = core.Format

const (
	FormatUnknown Format = core.FormatUnknown
	FormatJPEG    Format = core.FormatJPEG
	FormatPNG     Format = core.FormatPNG
	FormatWebP    Format = core.FormatWebP
	FormatTIFF    Format = core.FormatTIFF
	FormatGIF     Format = core.FormatGIF
	FormatPDF     Format = core.FormatPDF
	FormatSVG     Format = core.FormatSVG
	FormatHEIF    Format = core.FormatHEIF
	FormatAVIF    Format = core.FormatAVIF
	FormatJXL     Format = core.FormatJXL
	FormatQOI     Format = core.FormatQOI
	FormatBMP     Format = core.FormatBMP
	FormatMagick  Format = core.FormatMagick
)

// Angle is a rotation angle in degrees. Multiples of 45 use libvips rotation.
type Angle = core.Angle

const (
	Angle0   Angle = core.Angle0
	Angle45  Angle = core.Angle45
	Angle90  Angle = core.Angle90
	Angle135 Angle = core.Angle135
	Angle180 Angle = core.Angle180
	Angle225 Angle = core.Angle225
	Angle270 Angle = core.Angle270
	Angle315 Angle = core.Angle315
)

// Gravity selects the origin for cover crops.
type Gravity = core.Gravity

const (
	GravityCenter Gravity = core.GravityCenter
	GravityNorth  Gravity = core.GravityNorth
	GravityEast   Gravity = core.GravityEast
	GravitySouth  Gravity = core.GravitySouth
	GravityWest   Gravity = core.GravityWest
	GravitySmart  Gravity = core.GravitySmart
)

// Interpolator selects the resampling kernel.
type Interpolator = core.Interpolator

const (
	InterpolatorBicubic  Interpolator = core.InterpolatorBicubic
	InterpolatorBilinear Interpolator = core.InterpolatorBilinear
	InterpolatorNohalo   Interpolator = core.InterpolatorNohalo
	InterpolatorNearest  Interpolator = core.InterpolatorNearest
	InterpolatorLanczos2 Interpolator = core.InterpolatorLanczos2
	InterpolatorLanczos3 Interpolator = core.InterpolatorLanczos3
	InterpolatorLBB      Interpolator = core.InterpolatorLBB
)

// Direction selects the axis for flips.
type Direction = core.Direction

const (
	DirectionHorizontal Direction = core.DirectionHorizontal
	DirectionVertical   Direction = core.DirectionVertical
)

// Interpretation maps libvips colour interpretations.
type Interpretation = core.Interpretation

const (
	InterpretationUnspecified Interpretation = core.InterpretationUnspecified
	InterpretationError       Interpretation = core.InterpretationError
	InterpretationMultiband   Interpretation = core.InterpretationMultiband
	InterpretationBW          Interpretation = core.InterpretationBW
	InterpretationCMYK        Interpretation = core.InterpretationCMYK
	InterpretationRGB         Interpretation = core.InterpretationRGB
	InterpretationSRGB        Interpretation = core.InterpretationSRGB
	InterpretationRGB16       Interpretation = core.InterpretationRGB16
	InterpretationGREY16      Interpretation = core.InterpretationGREY16
	InterpretationScRGB       Interpretation = core.InterpretationScRGB
	InterpretationLAB         Interpretation = core.InterpretationLAB
	InterpretationXYZ         Interpretation = core.InterpretationXYZ
)

// Extend controls how pixels outside the original bounds are generated.
type Extend = core.Extend

const (
	ExtendBlack      Extend = core.ExtendBlack
	ExtendCopy       Extend = core.ExtendCopy
	ExtendRepeat     Extend = core.ExtendRepeat
	ExtendMirror     Extend = core.ExtendMirror
	ExtendWhite      Extend = core.ExtendWhite
	ExtendBackground Extend = core.ExtendBackground
	ExtendLast       Extend = core.ExtendLast
)

// AccessMode selects the libvips loader access pattern.
type AccessMode = core.AccessMode

const (
	AccessDefault    AccessMode = core.AccessDefault
	AccessRandom     AccessMode = core.AccessRandom
	AccessSequential AccessMode = core.AccessSequential
)

// FailOn selects how strictly libvips reports truncated or corrupt input.
type FailOn = core.FailOn

const (
	FailOnDefault   FailOn = core.FailOnDefault
	FailOnNone      FailOn = core.FailOnNone
	FailOnTruncated FailOn = core.FailOnTruncated
	FailOnError     FailOn = core.FailOnError
	FailOnWarning   FailOn = core.FailOnWarning
)

// Color is an 8-bit RGB colour; alpha is managed by the image itself.
type Color = core.Color

var (
	ColorBlack = core.ColorBlack
	ColorWhite = core.ColorWhite
)

// GaussianBlur controls libvips gaussblur.
type GaussianBlur = core.GaussianBlur

// Sharpen controls libvips sharpen.
type Sharpen = core.Sharpen

// Options controls decoding-independent transformations and encoding. Fields\n// are grouped by concern; zero values select the documented defaults.
type Options = core.Options

// Size is a pixel dimension pair.
type Size = core.Size

// ImageMetadata is the header metadata of an image.
type ImageMetadata = core.ImageMetadata

// EXIF contains the common EXIF fields exposed by libvips.
type EXIF = core.EXIF

// MemoryInfo reflects libvips tracked allocations.
type MemoryInfo = core.MemoryInfo

// Config controls libvips process-global tuning.
type Config = core.Config

// LoadOptions tunes how a buffer/file is loaded. Use the With* helpers.
type LoadOptions = core.LoadOptions

// LoadOption customises loading.
type LoadOption = core.LoadOption
