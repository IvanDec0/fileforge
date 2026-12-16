package core

import (
	"fmt"
	"strconv"
	"strings"
	"time"
)

// Color is an RGB color. The zero value is black. Auto selects the document
// automatic color when supported by the property.
type Color struct {
	R, G, B uint8
	Auto    bool
}

var (
	Black = Color{R: 0, G: 0, B: 0}
	White = Color{R: 255, G: 255, B: 255}
	Red   = Color{R: 255, G: 0, B: 0}
)

// RGB builds a Color from 8-bit channels.
func RGB(r, g, b uint8) Color { return Color{R: r, G: g, B: b} }

// Hex parses "RRGGBB" or "#RRGGBB". "auto" returns the automatic color.
func Hex(value string) (Color, error) {
	v := strings.TrimSpace(strings.TrimPrefix(strings.TrimSpace(value), "#"))
	if strings.EqualFold(v, "auto") {
		return Color{Auto: true}, nil
	}
	if len(v) != 6 {
		return Color{}, fmt.Errorf("%w: invalid color %q", ErrInvalidOption, value)
	}
	n, err := strconv.ParseUint(v, 16, 32)
	if err != nil {
		return Color{}, fmt.Errorf("%w: invalid color %q", ErrInvalidOption, value)
	}
	return Color{R: uint8(n >> 16), G: uint8(n >> 8), B: uint8(n)}, nil
}

// MustHex parses a color and returns black on error.
func MustHex(value string) Color {
	c, err := Hex(value)
	if err != nil {
		return Black
	}
	return c
}

// HexString returns the six uppercase hex digits (or "auto").
func (c Color) HexString() string {
	if c.Auto {
		return "auto"
	}
	return fmt.Sprintf("%02X%02X%02X", c.R, c.G, c.B)
}

// String implements fmt.Stringer.
func (c Color) String() string { return "#" + c.HexString() }

// ThemeColor names a color slot in the document theme.
type ThemeColor string

const (
	ThemeDark1        ThemeColor = "dark1"
	ThemeLight1       ThemeColor = "light1"
	ThemeDark2        ThemeColor = "dark2"
	ThemeLight2       ThemeColor = "light2"
	ThemeAccent1      ThemeColor = "accent1"
	ThemeAccent2      ThemeColor = "accent2"
	ThemeAccent3      ThemeColor = "accent3"
	ThemeAccent4      ThemeColor = "accent4"
	ThemeAccent5      ThemeColor = "accent5"
	ThemeAccent6      ThemeColor = "accent6"
	ThemeHyperlink    ThemeColor = "hyperlink"
	ThemeFollowedLink ThemeColor = "followedHyperlink"
	ThemeBackground1  ThemeColor = "background1"
	ThemeText1        ThemeColor = "text1"
	ThemeBackground2  ThemeColor = "background2"
	ThemeText2        ThemeColor = "text2"
)

// ColorSpec is a color plus optional theme slot and tint/shade adjustments.
type ColorSpec struct {
	Color      Color
	Set        bool
	Theme      ThemeColor
	ThemeTint  string
	ThemeShade string
}

// Alignment is paragraph/cell horizontal alignment.
type Alignment string

const (
	AlignLeft       Alignment = "left"
	AlignCenter     Alignment = "center"
	AlignRight      Alignment = "right"
	AlignJustify    Alignment = "both"
	AlignDistribute Alignment = "distribute"
	AlignStart      Alignment = "start"
	AlignEnd        Alignment = "end"
)

// Valign is vertical cell/run alignment.
type Valign string

const (
	ValignTop         Valign = "top"
	ValignCenter      Valign = "center"
	ValignBottom      Valign = "bottom"
	ValignBaseline    Valign = "baseline"
	ValignSuperscript Valign = "superscript"
	ValignSubscript   Valign = "subscript"
)

// BreakType describes a run break.
type BreakType string

const (
	BreakPage   BreakType = "page"
	BreakColumn BreakType = "column"
	BreakLine   BreakType = "textWrapping"
)

// SectionBreakType describes how a section starts.
type SectionBreakType string

const (
	SectionNextPage   SectionBreakType = "nextPage"
	SectionContinuous SectionBreakType = "continuous"
	SectionEvenPage   SectionBreakType = "evenPage"
	SectionOddPage    SectionBreakType = "oddPage"
	SectionNextColumn SectionBreakType = "nextColumn"
)

// Orientation is the section page orientation.
type Orientation string

const (
	Portrait  Orientation = "portrait"
	Landscape Orientation = "landscape"
)

// PageSize holds page dimensions; for landscape Word swaps width/height
// relative to the manufacturer's portrait dimensions.
type PageSize struct {
	Width  Twips
	Height Twips
}

var (
	PageA3      = PageSize{Width: Millimeters(297), Height: Millimeters(420)}
	PageA4      = PageSize{Width: Millimeters(210), Height: Millimeters(297)}
	PageA5      = PageSize{Width: Millimeters(148), Height: Millimeters(210)}
	PageLetter  = PageSize{Width: Inches(8.5), Height: Inches(11)}
	PageLegal   = PageSize{Width: Inches(8.5), Height: Inches(14)}
	PageTabloid = PageSize{Width: Inches(11), Height: Inches(17)}
)

// Margins holds page margins and header/footer distances in twips.
type Margins struct {
	Top, Right, Bottom, Left Twips
	Header, Footer           Twips
	Gutter                   Twips
}

// BorderStyle is a WordprocessingML border pattern.
type BorderStyle string

const (
	BorderNone           BorderStyle = "nil"
	BorderSingle         BorderStyle = "single"
	BorderThick          BorderStyle = "thick"
	BorderDouble         BorderStyle = "double"
	BorderDotted         BorderStyle = "dotted"
	BorderDashed         BorderStyle = "dashed"
	BorderDotDash        BorderStyle = "dotDash"
	BorderDotDotDash     BorderStyle = "dotDotDash"
	BorderTriple         BorderStyle = "triple"
	BorderWave           BorderStyle = "wave"
	BorderDoubleWave     BorderStyle = "doubleWave"
	BorderDashSmallGap   BorderStyle = "dashSmallGap"
	BorderDashDotStroked BorderStyle = "dashDotStroked"
	BorderThreeDEmboss   BorderStyle = "threeDEmboss"
	BorderThreeDEngrave  BorderStyle = "threeDEngrave"
	BorderOutset         BorderStyle = "outset"
	BorderInset          BorderStyle = "inset"
)

// Border is one border edge.
type Border struct {
	Style BorderStyle
	Size  EighthsPoint
	Space Twips
	Color ColorSpec
}

// Borders groups the four sides plus inside edges and diagonals.
type Borders struct {
	Top, Left, Bottom, Right Border
	InsideH, InsideV         Border
	DiagonalDown             Border
	DiagonalUp               Border
	HasInside                bool
}

// ShadingPattern names the Word shading pattern.
type ShadingPattern string

const (
	ShadingClear      ShadingPattern = "clear"
	ShadingSolid      ShadingPattern = "solid"
	ShadingPercent5   ShadingPattern = "pct5"
	ShadingPercent10  ShadingPattern = "pct10"
	ShadingPercent20  ShadingPattern = "pct20"
	ShadingPercent25  ShadingPattern = "pct25"
	ShadingPercent50  ShadingPattern = "pct50"
	ShadingDiagStripe ShadingPattern = "diagStripe"
	ShadingHorzStripe ShadingPattern = "horzStripe"
	ShadingVertStripe ShadingPattern = "vertStripe"
)

// Shading describes a background fill/pattern.
type Shading struct {
	Pattern ShadingPattern
	Color   ColorSpec
	Fill    ColorSpec
	Present bool
}

// UnderlineStyle is the w:u value.
type UnderlineStyle string

const (
	UnderlineNone        UnderlineStyle = "none"
	UnderlineSingle      UnderlineStyle = "single"
	UnderlineWords       UnderlineStyle = "words"
	UnderlineDouble      UnderlineStyle = "double"
	UnderlineThick       UnderlineStyle = "thick"
	UnderlineDotted      UnderlineStyle = "dotted"
	UnderlineDottedHeavy UnderlineStyle = "dottedHeavy"
	UnderlineDash        UnderlineStyle = "dash"
	UnderlineDashHeavy   UnderlineStyle = "dashedHeavy"
	UnderlineDotDash     UnderlineStyle = "dotDash"
	UnderlineDotDotDash  UnderlineStyle = "dotDotDash"
	UnderlineWave        UnderlineStyle = "wave"
	UnderlineDoubleWave  UnderlineStyle = "doubleWave"
)

// Highlight colors defined by WordprocessingML.
type Highlight string

const (
	HighlightNone        Highlight = "none"
	HighlightBlack       Highlight = "black"
	HighlightBlue        Highlight = "blue"
	HighlightCyan        Highlight = "cyan"
	HighlightGreen       Highlight = "green"
	HighlightMagenta     Highlight = "magenta"
	HighlightRed         Highlight = "red"
	HighlightYellow      Highlight = "yellow"
	HighlightWhite       Highlight = "white"
	HighlightDarkBlue    Highlight = "darkBlue"
	HighlightDarkCyan    Highlight = "darkCyan"
	HighlightDarkGreen   Highlight = "darkGreen"
	HighlightDarkMagenta Highlight = "darkMagenta"
	HighlightDarkRed     Highlight = "darkRed"
	HighlightDarkYellow  Highlight = "darkYellow"
	HighlightDarkGray    Highlight = "darkGray"
	HighlightLightGray   Highlight = "lightGray"
)

// HighlightColor maps a fixed highlight value to RGB for rendering.
func HighlightColor(h Highlight) Color {
	switch h {
	case HighlightBlack:
		return RGB(0, 0, 0)
	case HighlightBlue:
		return RGB(0, 0, 255)
	case HighlightCyan:
		return RGB(0, 255, 255)
	case HighlightGreen:
		return RGB(0, 128, 0)
	case HighlightMagenta:
		return RGB(255, 0, 255)
	case HighlightRed:
		return RGB(255, 0, 0)
	case HighlightYellow:
		return RGB(255, 255, 0)
	case HighlightWhite:
		return RGB(255, 255, 255)
	case HighlightDarkBlue:
		return RGB(0, 0, 128)
	case HighlightDarkCyan:
		return RGB(0, 128, 128)
	case HighlightDarkGreen:
		return RGB(0, 128, 0)
	case HighlightDarkMagenta:
		return RGB(128, 0, 128)
	case HighlightDarkRed:
		return RGB(128, 0, 0)
	case HighlightDarkYellow:
		return RGB(128, 128, 0)
	case HighlightDarkGray:
		return RGB(128, 128, 128)
	case HighlightLightGray:
		return RGB(211, 211, 211)
	default:
		return White
	}
}

// TabAlignment is a tab stop alignment.
type TabAlignment string

const (
	TabLeft    TabAlignment = "left"
	TabCenter  TabAlignment = "center"
	TabRight   TabAlignment = "right"
	TabDecimal TabAlignment = "decimal"
	TabBar     TabAlignment = "bar"
	TabClear   TabAlignment = "clear"
)

// TabLeader is a tab leader style.
type TabLeader string

const (
	LeaderNone       TabLeader    = "none"
	LeaderDot        TabLeader    = "dot"
	LeaderHyphen     TabLeader    = "hyphen"
	LeaderUnderscore TabLeader    = "underscore"
	LeaderMiddleDot  LeaderLeader = "middleDot"
)

// LeaderLeader alias is defined below to keep names readable.
type LeaderLeader = TabLeader

// TabStop defines a custom tab stop.
type TabStop struct {
	Alignment TabAlignment
	Position  Twips
	Leader    TabLeader
}

// LineRule describes spacing line rule.
type LineRule string

const (
	LineAuto    LineRule = "auto"
	LineExact   LineRule = "exact"
	LineAtLeast LineRule = "atLeast"
)

// FieldType enumerates common field instructions.
type FieldType string

const (
	FieldPage         FieldType = "PAGE"
	FieldNumPages     FieldType = "NUMPAGES"
	FieldSectionPages FieldType = "SECTIONPAGES"
	FieldSection      FieldType = "SECTION"
	FieldDate         FieldType = "DATE"
	FieldTime         FieldType = "TIME"
	FieldTOC          FieldType = "TOC"
	FieldHyperlink    FieldType = "HYPERLINK"
	FieldStyleRef     FieldType = "STYLEREF"
	FieldRef          FieldType = "REF"
	FieldPageRef      FieldType = "PAGEREF"
	FieldNoteRef      FieldType = "NOTEREF"
	FieldSeq          FieldType = "SEQ"
	FieldMergedField  FieldType = "MERGEFIELD"
	FieldIf           FieldType = "IF"
	FieldDocProperty  FieldType = "DOCPROPERTY"
	FieldSymbol       FieldType = "SYMBOL"
	FieldFilename     FieldType = "FILENAME"
	FieldTitle        FieldType = "TITLE"
	FieldAuthor       FieldType = "AUTHOR"
	FieldCustom       FieldType = "CUSTOM"
)

// ImageKind identifies embedded image media formats.
type ImageKind string

const (
	ImagePNG  ImageKind = "png"
	ImageJPEG ImageKind = "jpeg"
	ImageGIF  ImageKind = "gif"
	ImageWebP ImageKind = "webp"
	ImageBMP  ImageKind = "bmp"
	ImageTIFF ImageKind = "tiff"
	ImageSVG  ImageKind = "svg"
)

// ContentType returns the media MIME type for an image kind.
func (k ImageKind) ContentType() string {
	switch k {
	case ImagePNG:
		return "image/png"
	case ImageJPEG:
		return "image/jpeg"
	case ImageGIF:
		return "image/gif"
	case ImageWebP:
		return "image/webp"
	case ImageBMP:
		return "image/bmp"
	case ImageTIFF:
		return "image/tiff"
	case ImageSVG:
		return "image/svg+xml"
	default:
		return "application/octet-stream"
	}
}

// Extension returns the canonical filename extension without dot.
func (k ImageKind) Extension() string {
	switch k {
	case ImagePNG:
		return "png"
	case ImageJPEG:
		return "jpeg"
	case ImageGIF:
		return "gif"
	case ImageWebP:
		return "webp"
	case ImageBMP:
		return "bmp"
	case ImageTIFF:
		return "tiff"
	case ImageSVG:
		return "svg"
	default:
		return "bin"
	}
}

// ImageWrap describes floating image wrap mode.
type ImageWrap string

const (
	WrapInline       ImageWrap = ""
	WrapSquare       ImageWrap = "square"
	WrapTight        ImageWrap = "tight"
	WrapThrough      ImageWrap = "through"
	WrapTopAndBottom ImageWrap = "topAndBottom"
	WrapNone         ImageWrap = "none"
)

// HorizontalRelative names anchor horizontal positioning context.
type HorizontalRelative string

const (
	RelativeMargin        HorizontalRelative = "margin"
	RelativePage          HorizontalRelative = "page"
	RelativeColumn        HorizontalRelative = "column"
	RelativeCharacter     HorizontalRelative = "character"
	RelativeLeftMargin    HorizontalRelative = "leftMargin"
	RelativeRightMargin   HorizontalRelative = "rightMargin"
	RelativeInsideMargin  HorizontalRelative = "insideMargin"
	RelativeOutsideMargin HorizontalRelative = "outsideMargin"
)

// VerticalRelative names anchor vertical positioning context.
type VerticalRelative string

const (
	VRelativeMargin        VerticalRelative = "margin"
	VRelativePage          VerticalRelative = "page"
	VRelativeParagraph     VerticalRelative = "paragraph"
	VRelativeLine          VerticalRelative = "line"
	VRelativeTopMargin     VerticalRelative = "topMargin"
	VRelativeBottomMargin  VerticalRelative = "bottomMargin"
	VRelativeInsideMargin  VerticalRelative = "insideMargin"
	VRelativeOutsideMargin VerticalRelative = "outsideMargin"
)

// ImagePosition describes a floating image anchor.
type ImagePosition struct {
	HorizontalRelative HorizontalRelative
	HorizontalOffset   EMU
	HorizontalAlign    string
	VerticalRelative   VerticalRelative
	VerticalOffset     EMU
	VerticalAlign      string
	Wrap               ImageWrap
	BehindDoc          bool
	Locked             bool
	AllowOverlap       bool
	ZOrder             uint32
}

// Image is an embedded image payload with intrinsic dimensions and placement.
type Image struct {
	Kind        ImageKind
	Data        []byte
	Filename    string
	PixelWidth  int
	PixelHeight int
	Width       EMU
	Height      EMU
	AltText     string
	Title       string
	Position    *ImagePosition
	CropTop     float64
	CropRight   float64
	CropBottom  float64
	CropLeft    float64
	Rotation    float64
	FlipH       bool
	FlipV       bool
}

func (*Image) runContentMarker() {}

// Metadata holds core document properties.
type Metadata struct {
	Title          string
	Subject        string
	Creator        string
	LastModifiedBy string
	Keywords       string
	Description    string
	Category       string
	Language       string
	Revision       string
	Created        time.Time
	Modified       time.Time
}

// TableWidthType is the table/cell width unit.
type TableWidthType string

const (
	WidthAuto TableWidthType = "auto"
	WidthDxa  TableWidthType = "dxa"
	WidthPct  TableWidthType = "pct"
)

// Width is a table/cell width value.
type Width struct {
	Type      TableWidthType
	Twips     Twips
	Percent   Percent
	Value50th int
}

// TableLayout is fixed/autofit layout.
type TableLayout string

const (
	TableLayoutAuto  TableLayout = "autofit"
	TableLayoutFixed TableLayout = "fixed"
)

// VerticalMerge describes a vertically merged cell state.
type VerticalMerge string

const (
	VMergeNone     VerticalMerge = ""
	VMergeRestart  VerticalMerge = "restart"
	VMergeContinue VerticalMerge = "continue"
)

// SectionColumns describes newspaper columns.
type SectionColumns struct {
	Count     int
	Space     Twips
	Equal     bool
	Separator bool
	Columns   []ColumnWidth
}

// ColumnWidth describes one custom column.
type ColumnWidth struct {
	Width Twips
	Space Twips
}

// PageNumberFormat names a page numbering format.
type PageNumberFormat string

const (
	PageNumDecimal     PageNumberFormat = "decimal"
	PageNumUpperRoman  PageNumberFormat = "upperRoman"
	PageNumLowerRoman  PageNumberFormat = "lowerRoman"
	PageNumUpperLetter PageNumberFormat = "upperLetter"
	PageNumLowerLetter PageNumberFormat = "lowerLetter"
)

// NotePosition describes footnote/endnote placement.
type NotePosition string

const (
	NotesPageBottom  NotePosition = "pageBottom"
	NotesBeneathText NotePosition = "beneathText"
	NotesSectEnd     NotePosition = "sectEnd"
	NotesDocEnd      NotePosition = "docEnd"
)

// NoteNumbering describes footnote/endnote numbering.
type NoteNumbering struct {
	Format   PageNumberFormat
	Start    int
	Position NotePosition
}

// RevisionInfo links a tracked change to its author and timestamp.
type RevisionInfo struct {
	ID     string
	Author string
	Date   time.Time
}

// OpenOptions limits resources consumed while opening untrusted packages.
type OpenOptions struct {
	MaxParts       int
	MaxPartBytes   int64
	MaxTotalBytes  int64
	MaxXMLElements int
	MaxXMLDepth    int
	// Lenient tolerates malformed or unsupported content instead of failing.
	Lenient bool
}

// DefaultOpenOptions returns safe defaults for untrusted DOCX input.
func DefaultOpenOptions() OpenOptions {
	return OpenOptions{
		MaxParts:       10000,
		MaxPartBytes:   64 << 20,
		MaxTotalBytes:  512 << 20,
		MaxXMLElements: 1_000_000,
		MaxXMLDepth:    512,
	}
}

// SaveOptions controls package serialization.
type SaveOptions struct {
	Deterministic bool
}

// Config is the initial document configuration.
type Config struct {
	PageSize    PageSize
	Orientation Orientation
	Margins     Margins
	Metadata    Metadata
	Language    string
	Save        SaveOptions
	Open        OpenOptions
}

// DefaultConfig returns library defaults: A4 portrait with Word's standard
// 1 inch margins and 0.5 inch header/footer distances.
func DefaultConfig() Config {
	return Config{
		PageSize:    PageA4,
		Orientation: Portrait,
		Margins: Margins{
			Top: Inches(1), Right: Inches(1), Bottom: Inches(1), Left: Inches(1),
			Header: Inches(0.5), Footer: Inches(0.5),
		},
		Save: SaveOptions{Deterministic: true},
		Open: DefaultOpenOptions(),
	}
}

// Option mutates Config during New/Open.
type Option func(*Config)
