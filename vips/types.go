package vips

import (
	"fmt"
	"strings"
)

// Format identifies an image container format.
type Format int

const (
	FormatUnknown Format = iota
	FormatJPEG
	FormatPNG
	FormatWebP
	FormatTIFF
	FormatGIF
	FormatPDF
	FormatSVG
	FormatHEIF
	FormatAVIF
	FormatJXL
	FormatQOI
	FormatBMP
	FormatMagick
)

var formatNames = map[Format]string{
	FormatUnknown: "unknown",
	FormatJPEG:    "jpeg",
	FormatPNG:     "png",
	FormatWebP:    "webp",
	FormatTIFF:    "tiff",
	FormatGIF:     "gif",
	FormatPDF:     "pdf",
	FormatSVG:     "svg",
	FormatHEIF:    "heif",
	FormatAVIF:    "avif",
	FormatJXL:     "jxl",
	FormatQOI:     "qoi",
	FormatBMP:     "bmp",
	FormatMagick:  "magick",
}

var formatExtensions = map[Format]string{
	FormatJPEG:   "jpg",
	FormatPNG:    "png",
	FormatWebP:   "webp",
	FormatTIFF:   "tiff",
	FormatGIF:    "gif",
	FormatPDF:    "pdf",
	FormatSVG:    "svg",
	FormatHEIF:   "heif",
	FormatAVIF:   "avif",
	FormatJXL:    "jxl",
	FormatQOI:    "qoi",
	FormatBMP:    "bmp",
	FormatMagick: "",
}

var formatMIMEs = map[Format]string{
	FormatJPEG: "image/jpeg",
	FormatPNG:  "image/png",
	FormatWebP: "image/webp",
	FormatTIFF: "image/tiff",
	FormatGIF:  "image/gif",
	FormatPDF:  "application/pdf",
	FormatSVG:  "image/svg+xml",
	FormatHEIF: "image/heif",
	FormatAVIF: "image/avif",
	FormatJXL:  "image/jxl",
	FormatQOI:  "image/qoi",
	FormatBMP:  "image/bmp",
}

func (f Format) String() string {
	if name, ok := formatNames[f]; ok {
		return name
	}
	return "unknown"
}

// Extension returns the conventional lowercase file extension without a dot.
func (f Format) Extension() string {
	if ext, ok := formatExtensions[f]; ok {
		return ext
	}
	return ""
}

// MIME returns the registered MIME type for the format, or "" when unknown.
func (f Format) MIME() string { return formatMIMEs[f] }

// ParseFormat resolves common format names and aliases (jpg, tif, heic, ...).
func ParseFormat(name string) (Format, bool) {
	switch strings.ToLower(strings.TrimSpace(name)) {
	case "jpeg", "jpg", "jpe", "jfif":
		return FormatJPEG, true
	case "png":
		return FormatPNG, true
	case "webp":
		return FormatWebP, true
	case "tiff", "tif":
		return FormatTIFF, true
	case "gif":
		return FormatGIF, true
	case "pdf":
		return FormatPDF, true
	case "svg":
		return FormatSVG, true
	case "heif", "heic", "heix", "hevc", "hevx", "mif1", "msf1":
		return FormatHEIF, true
	case "avif", "avis":
		return FormatAVIF, true
	case "jxl", "jpegxl":
		return FormatJXL, true
	case "qoi":
		return FormatQOI, true
	case "bmp", "dib":
		return FormatBMP, true
	case "magick", "miff":
		return FormatMagick, true
	default:
		return FormatUnknown, false
	}
}

// AllFormats returns every format known to the package in stable order.
func AllFormats() []Format {
	return []Format{
		FormatJPEG, FormatPNG, FormatWebP, FormatTIFF, FormatGIF,
		FormatPDF, FormatSVG, FormatHEIF, FormatAVIF, FormatJXL,
		FormatQOI, FormatBMP, FormatMagick,
	}
}

// Angle is a rotation angle in degrees. Multiples of 45 use libvips' exact
// 45-degree rotation operations; arbitrary angles use vips_rotate.
type Angle int

const (
	Angle0   Angle = 0
	Angle45  Angle = 45
	Angle90  Angle = 90
	Angle135 Angle = 135
	Angle180 Angle = 180
	Angle225 Angle = 225
	Angle270 Angle = 270
	Angle315 Angle = 315
)

// Gravity selects the origin for cover crops.
type Gravity int

const (
	GravityCenter Gravity = iota
	GravityNorth
	GravityEast
	GravitySouth
	GravityWest
	GravitySmart
)

// Interpolator selects the resampling kernel.
type Interpolator int

const (
	InterpolatorBicubic Interpolator = iota
	InterpolatorBilinear
	InterpolatorNohalo
	InterpolatorNearest
	InterpolatorLanczos2
	InterpolatorLanczos3
	InterpolatorLBB
)

var interpolatorNames = map[Interpolator]string{
	InterpolatorBicubic:  "bicubic",
	InterpolatorBilinear: "bilinear",
	InterpolatorNohalo:   "nohalo",
	InterpolatorNearest:  "nearest",
	InterpolatorLanczos2: "lanczos2",
	InterpolatorLanczos3: "lanczos3",
	InterpolatorLBB:      "lbb",
}

func (i Interpolator) String() string {
	if name, ok := interpolatorNames[i]; ok {
		return name
	}
	return "bicubic"
}

// Direction selects the axis for flips/joins.
type Direction int

const (
	DirectionHorizontal Direction = iota
	DirectionVertical
)

// Interpretation maps libvips colour interpretations. The zero value asks the
// library to choose the sensible default (sRGB) during encoding.
type Interpretation int

const (
	InterpretationUnspecified Interpretation = iota
	InterpretationError
	InterpretationMultiband
	InterpretationBW
	InterpretationCMYK
	InterpretationRGB
	InterpretationSRGB
	InterpretationRGB16
	InterpretationGREY16
	InterpretationScRGB
	InterpretationLAB
	InterpretationXYZ
)

var interpretationNames = map[Interpretation]string{
	InterpretationError:     "error",
	InterpretationMultiband: "multiband",
	InterpretationBW:        "b-w",
	InterpretationCMYK:      "cmyk",
	InterpretationRGB:       "rgb",
	InterpretationSRGB:      "srgb",
	InterpretationRGB16:     "rgb16",
	InterpretationGREY16:    "grey16",
	InterpretationScRGB:     "scrgb",
	InterpretationLAB:       "lab",
	InterpretationXYZ:       "xyz",
}

func (i Interpretation) String() string {
	if name, ok := interpretationNames[i]; ok {
		return name
	}
	return ""
}

// Extend controls how pixels outside the original bounds are generated.
type Extend int

const (
	ExtendBlack Extend = iota
	ExtendCopy
	ExtendRepeat
	ExtendMirror
	ExtendWhite
	ExtendBackground
	ExtendLast
)

// Color is an 8-bit RGB colour; alpha is managed by the image itself.
type Color struct {
	R, G, B uint8
}

var (
	ColorBlack = Color{0, 0, 0}
	ColorWhite = Color{255, 255, 255}
)

// Hex returns the lowercase #rrggbb representation.
func (c Color) Hex() string { return fmt.Sprintf("#%02x%02x%02x", c.R, c.G, c.B) }

// GaussianBlur controls libvips gaussblur.
type GaussianBlur struct {
	Sigma   float64
	MinAmpl float64
}

// Sharpen controls libvips sharpen.
type Sharpen struct {
	Radius int
	X1     float64
	Y2     float64
	Y3     float64
	M1     float64
	M2     float64
}

// Options controls decoding-independent transformations and encoding. Fields
// are grouped by concern; zero values select the documented defaults (quality
// 75, compression 6, sRGB output, input format retained).
type Options struct {
	// Target geometry.
	Width      int
	Height     int
	AreaWidth  int
	AreaHeight int
	Top        int
	Left       int
	Zoom       int

	// Geometry strategy.
	Crop          bool
	SmartCrop     bool // Deprecated: use Gravity: GravitySmart.
	Enlarge       bool
	Embed         bool
	Flip          bool
	Flop          bool
	Force         bool
	Trim          bool
	Rotate        Angle
	RotateDegrees float64
	Extend        Extend
	Background    *Color
	Gravity       Gravity
	Interpolator  Interpolator

	// Orientation and colour pipeline.
	NoAutoRotate   bool
	NoProfile      bool
	StripMetadata  bool
	Interpretation Interpretation
	InputICC       string
	OutputICC      string

	// Effects.
	GaussianBlur GaussianBlur
	Sharpen      Sharpen
	Threshold    float64
	Gamma        float64
	Brightness   float64
	Contrast     float64
	Invert       bool
	Normalize    bool

	// Encoding.
	Type        Format
	Quality     int
	Compression int
	// Speed selects encoder speed/effort where the format supports it:
	// higher is faster. PNG maps effort = clamp(10-Speed, 1, 10) and AVIF
	// maps effort = clamp(9-Speed, 0, 9) to preserve the legacy 0-8 range.
	// WebP and JXL use their own effort defaults when Speed is 0 and map
	// positive values as documented in the package README.
	Speed     int
	Interlace bool
	Lossless  bool
	Palette   bool
}

// Size is a pixel dimension pair.
type Size struct {
	Width  int
	Height int
}

// ImageMetadata is the basic metadata read from an image header.
type ImageMetadata struct {
	Size        Size
	Channels    int
	Alpha       bool
	Profile     bool
	Type        string
	Format      Format
	Space       string
	Colourspace string
	Orientation int
	Pages       int
	PageHeight  int
	DensityX    float64
	DensityY    float64
	Loader      string
	EXIF        EXIF
}

// EXIF contains the common EXIF fields exposed by libvips.
type EXIF struct {
	Make                    string
	Model                   string
	Orientation             int
	XResolution             string
	YResolution             string
	ResolutionUnit          int
	Software                string
	Datetime                string
	YCbCrPositioning        int
	Compression             int
	ExposureTime            string
	FNumber                 string
	ExposureProgram         int
	ISOSpeedRatings         int
	ExifVersion             string
	DateTimeOriginal        string
	DateTimeDigitized       string
	ComponentsConfiguration string
	ShutterSpeedValue       string
	ApertureValue           string
	BrightnessValue         string
	ExposureBiasValue       string
	MeteringMode            int
	Flash                   int
	FocalLength             string
	SubjectArea             string
	MakerNote               string
	SubSecTimeOriginal      string
	SubSecTimeDigitized     string
	ColorSpace              int
	PixelXDimension         int
	PixelYDimension         int
	SensingMethod           int
	SceneType               string
	ExposureMode            int
	WhiteBalance            int
	FocalLengthIn35mmFilm   int
	SceneCaptureType        int
	GPSLatitudeRef          string
	GPSLatitude             string
	GPSLongitudeRef         string
	GPSLongitude            string
	GPSAltitudeRef          string
	GPSAltitude             string
	GPSSpeedRef             string
	GPSSpeed                string
	GPSImgDirectionRef      string
	GPSImgDirection         string
	GPSDestBearingRef       string
	GPSDestBearing          string
	GPSDateStamp            string
}

// AccessMode selects the libvips loader access pattern.
type AccessMode int

const (
	AccessDefault AccessMode = iota
	AccessRandom
	AccessSequential
)

// FailOn selects how strictly libvips reports truncated or corrupt input.
type FailOn int

const (
	FailOnDefault FailOn = iota
	FailOnNone
	FailOnTruncated
	FailOnError
	FailOnWarning
)

// LoadOptions tunes how a buffer/file is loaded. Use the With* helpers.
type LoadOptions struct {
	Access       AccessMode
	FailOn       FailOn
	Shrink       int
	Page         int
	OptionString string
}

// LoadOption customises loading.
type LoadOption func(*LoadOptions)

func WithAccess(mode AccessMode) LoadOption {
	return func(o *LoadOptions) { o.Access = mode }
}

func WithFailOn(mode FailOn) LoadOption {
	return func(o *LoadOptions) { o.FailOn = mode }
}

// WithShrinkOnLoad asks loader to decode JPEG/WebP at 1/shrink scale.
func WithShrinkOnLoad(shrink int) LoadOption {
	return func(o *LoadOptions) { o.Shrink = shrink }
}

// WithPage loads a specific 1-based page of a multi-page document.
func WithPage(page int) LoadOption {
	return func(o *LoadOptions) { o.Page = page }
}

// WithLoaderOptions passes raw libvips loader option string, e.g.
// "shrink=2,access=sequential". It overrides the generic helpers.
func WithLoaderOptions(optionString string) LoadOption {
	return func(o *LoadOptions) { o.OptionString = strings.TrimSpace(optionString) }
}

// Config controls libvips process-global tuning.
type Config struct {
	// Concurrency is the number of libvips worker threads. Zero leaves the
	// libvips default; >0 calls vips_concurrency_set.
	Concurrency int
	// CacheMaxMem is the operation cache memory budget in bytes. Zero leaves
	// the libvips default.
	CacheMaxMem int64
	// CacheMaxOps is the operation cache entry budget. Zero leaves default.
	CacheMaxOps int
	// CacheTrace enables libvips cache tracing when true.
	CacheTrace bool
	// DisableVector disables SIMD vectorisation (useful when chasing bugs).
	DisableVector bool
	// MaxDimension optionally caps requested output/area sides. Zero means no
	// library-side cap beyond libvips limits.
	MaxDimension int
}

// MemoryInfo reflects libvips tracked allocations.
type MemoryInfo struct {
	Memory          int64
	MemoryHighwater int64
	Allocations     int64
}
