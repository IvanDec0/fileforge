package core

import "math"

// Unit conversion constants. WordprocessingML stores most measurements in
// twips (1/1440 inch, 1/20 point) and DrawingML positions in EMUs
// (914400 per inch). Character sizes use half-points and border widths use
// eighths of a point.
const (
	TwipsPerInch       = 1440
	TwipsPerPoint      = 20
	TwipsPerMM         = TwipsPerInch / 25.4
	EMUPerInch         = 914400
	EMUPerPoint        = 12700
	EMUPerTwip         = 635
	EMUPerPixel96      = 9525
	HalfPointsPerPoint = 2
)

// Twips is a length in 1/1440 inch.
type Twips int

// EMU is a length in English Metric Units (1/914400 inch).
type EMU int64

// Points converts points to twips.
func Points(v float64) Twips { return Twips(math.Round(v * TwipsPerPoint)) }

// Millimeters converts millimetres to twips.
func Millimeters(v float64) Twips { return Twips(math.Round(v * TwipsPerMM)) }

// Inches converts inches to twips.
func Inches(v float64) Twips { return Twips(math.Round(v * TwipsPerInch)) }

// Centimeters converts centimetres to twips.
func Centimeters(v float64) Twips { return Twips(math.Round(v * TwipsPerMM * 10)) }

// ToPoints returns the length in points.
func (t Twips) ToPoints() float64 { return float64(t) / TwipsPerPoint }

// ToMillimeters returns the length in millimetres.
func (t Twips) ToMillimeters() float64 { return float64(t) / TwipsPerMM }

// ToInches returns the length in inches.
func (t Twips) ToInches() float64 { return float64(t) / TwipsPerInch }

// EMUFromTwips converts a twip length to EMUs.
func EMUFromTwips(t Twips) EMU { return EMU(int64(t) * EMUPerTwip) }

// EMUFromPoints converts points to EMUs.
func EMUFromPoints(v float64) EMU { return EMU(math.Round(v * EMUPerPoint)) }

// EMUFromPixels converts pixels at 96 DPI to EMUs.
func EMUFromPixels(v float64) EMU { return EMU(math.Round(v * EMUPerPixel96)) }

// TwipsFromEMU converts EMUs to twips, rounding to nearest.
func TwipsFromEMU(v EMU) Twips { return Twips(math.Round(float64(v) / EMUPerTwip)) }

// PointsFromEMU converts EMUs to points.
func PointsFromEMU(v EMU) float64 { return float64(v) / EMUPerPoint }

// PixelsFromEMU converts EMUs to pixels at 96 DPI.
func PixelsFromEMU(v EMU) float64 { return float64(v) / EMUPerPixel96 }

// Percent is a WordprocessingML percentage in fiftieths of a percent
// (100% = 5000).
type Percent int

// Percentage converts a 0..100 value to Word's pct representation.
func Percentage(v float64) Percent { return Percent(math.Round(v * 50)) }

// Float returns the percentage as 0..100.
func (p Percent) Float() float64 { return float64(p) / 50 }

// HalfPoints represents font size in half-points.
type HalfPoints int

// FontSize converts a point size to half-points.
func FontSize(points float64) HalfPoints { return HalfPoints(math.Round(points * 2)) }

// Points returns the size in points.
func (h HalfPoints) Points() float64 { return float64(h) / 2 }

// EighthsPoint represents border widths in eighths of a point.
type EighthsPoint int

// BorderSize converts points to eighths of a point.
func BorderSize(points float64) EighthsPoint { return EighthsPoint(math.Round(points * 8)) }

// Points returns the border width in points.
func (e EighthsPoint) Points() float64 { return float64(e) / 8 }
