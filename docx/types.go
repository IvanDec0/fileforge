package docx

import "fileforge-desktop/docx/internal/core"

// Core domain model aliases.
type (
	Model                 = core.Document
	DocumentSettings      = core.DocumentSettings
	Metadata              = core.Metadata
	Section               = core.Section
	SectionColumns        = core.SectionColumns
	ColumnWidth           = core.ColumnWidth
	PageSize              = core.PageSize
	PageNumbering         = core.PageNumbering
	PageNumberFormat      = core.PageNumberFormat
	DocGrid               = core.DocGrid
	Margins               = core.Margins
	HeaderFooter          = core.HeaderFooter
	HeaderFooterType      = core.HeaderFooterType
	Block                 = core.Block
	Paragraph             = core.Paragraph
	RawBlock              = core.RawBlock
	RawInline             = core.RawInline
	RawRunContent         = core.RawRunContent
	ContentControlBlock   = core.ContentControlBlock
	ContentControlInline  = core.ContentControlInline
	ParagraphProperties   = core.ParagraphProperties
	ParagraphSpacing      = core.ParagraphSpacing
	Indent                = core.Indent
	FrameProperties       = core.FrameProperties
	Inline                = core.Inline
	Run                   = core.Run
	RunProperties         = core.RunProperties
	RunContent            = core.RunContent
	Text                  = core.Text
	Tab                   = core.Tab
	Break                 = core.Break
	NoBreakHyphen         = core.NoBreakHyphen
	SoftHyphen            = core.SoftHyphen
	Symbol                = core.Symbol
	FootnoteReference     = core.FootnoteReference
	EndnoteReference      = core.EndnoteReference
	CommentReference      = core.CommentReference
	Field                 = core.Field
	FieldType             = core.FieldType
	Hyperlink             = core.Hyperlink
	BookmarkStart         = core.BookmarkStart
	BookmarkEnd           = core.BookmarkEnd
	CommentRangeStart     = core.CommentRangeStart
	CommentRangeEnd       = core.CommentRangeEnd
	Revision              = core.Revision
	Table                 = core.Table
	TableRow              = core.TableRow
	TableCell             = core.TableCell
	TableProperties       = core.TableProperties
	TableRowProperties    = core.TableRowProperties
	TableCellProperties   = core.TableCellProperties
	CellMargins           = core.CellMargins
	TableLook             = core.TableLook
	Width                 = core.Width
	TableWidthType        = core.TableWidthType
	TableLayout           = core.TableLayout
	VerticalMerge         = core.VerticalMerge
	StyleSheet            = core.StyleSheet
	Style                 = core.Style
	StyleType             = core.StyleType
	StyleDefaults         = core.StyleDefaults
	TableStyleConditional = core.TableStyleConditional
	Numbering             = core.Numbering
	AbstractNum           = core.AbstractNum
	Num                   = core.Num
	LevelOverride         = core.LevelOverride
	NumberingLevel        = core.NumberingLevel
	NumberingRef          = core.NumberingRef
	PictureBullet         = core.PictureBullet
	Footnote              = core.Footnote
	Endnote               = core.Endnote
	NoteSettings          = core.NoteSettings
	NoteNumbering         = core.NoteNumbering
	NotePosition          = core.NotePosition
	Comment               = core.Comment
	Theme                 = core.Theme
	ThemeFonts            = core.ThemeFonts
	Font                  = core.Font
	FontSet               = core.FontSet
	Underline             = core.Underline
	UnderlineStyle        = core.UnderlineStyle
	Highlight             = core.Highlight
	Language              = core.Language
	Color                 = core.Color
	ColorSpec             = core.ColorSpec
	ThemeColor            = core.ThemeColor
	Alignment             = core.Alignment
	Valign                = core.Valign
	BreakType             = core.BreakType
	SectionBreakType      = core.SectionBreakType
	Orientation           = core.Orientation
	Border                = core.Border
	Borders               = core.Borders
	BorderStyle           = core.BorderStyle
	Shading               = core.Shading
	ShadingPattern        = core.ShadingPattern
	TabStop               = core.TabStop
	TabAlignment          = core.TabAlignment
	TabLeader             = core.TabLeader
	LineRule              = core.LineRule
	Image                 = core.Image
	ImageKind             = core.ImageKind
	ImageWrap             = core.ImageWrap
	ImagePosition         = core.ImagePosition
	HorizontalRelative    = core.HorizontalRelative
	VerticalRelative      = core.VerticalRelative
	Twips                 = core.Twips
	EMU                   = core.EMU
	Percent               = core.Percent
	HalfPoints            = core.HalfPoints
	EighthsPoint          = core.EighthsPoint

	Config      = core.Config
	Option      = core.Option
	OpenOptions = core.OpenOptions
	SaveOptions = core.SaveOptions
)

// Units and page sizes.
func Points(v float64) Twips             { return core.Points(v) }
func Millimeters(v float64) Twips        { return core.Millimeters(v) }
func Centimeters(v float64) Twips        { return core.Centimeters(v) }
func Inches(v float64) Twips             { return core.Inches(v) }
func EMUFromTwips(v Twips) EMU           { return core.EMUFromTwips(v) }
func EMUFromPoints(v float64) EMU        { return core.EMUFromPoints(v) }
func EMUFromPixels(v float64) EMU        { return core.EMUFromPixels(v) }
func FontSize(points float64) HalfPoints { return core.FontSize(points) }
func Percentage(v float64) Percent       { return core.Percentage(v) }

var (
	PageA3      = core.PageA3
	PageA4      = core.PageA4
	PageA5      = core.PageA5
	PageLetter  = core.PageLetter
	PageLegal   = core.PageLegal
	PageTabloid = core.PageTabloid
)

// Colors and helpers.
func RGB(r, g, b uint8) Color          { return core.RGB(r, g, b) }
func Hex(value string) (Color, error)  { return core.Hex(value) }
func MustHex(value string) Color       { return core.MustHex(value) }
func SolidShading(fill Color) *Shading { return core.SolidShading(fill) }

var (
	Black = core.Black
	White = core.White
	Red   = core.Red
)

// Constructors and configuration helpers.
func DefaultConfig() Config           { return core.DefaultConfig() }
func DefaultOpenOptions() OpenOptions { return core.DefaultOpenOptions() }
func NewParagraph(styleID string, content ...Inline) *Paragraph {
	return core.NewParagraph(styleID, content...)
}
func NewRun(text string, props RunProperties) *Run { return core.NewRun(text, props) }
func TextRun(text string) *Run                     { return core.TextRun(text) }

func WithPageSize(size PageSize) Option              { return core.WithPageSize(size) }
func WithOrientation(orientation Orientation) Option { return core.WithOrientation(orientation) }
func WithMargins(margins Margins) Option             { return core.WithMargins(margins) }
func WithMetadata(meta Metadata) Option              { return core.WithMetadata(meta) }
func WithLanguage(language string) Option            { return core.WithLanguage(language) }
func WithDeterministicOutput(enabled bool) Option    { return core.WithDeterministicOutput(enabled) }
func WithOpenOptions(opts OpenOptions) Option        { return core.WithOpenOptions(opts) }

// Enum constants.
const (
	Portrait  Orientation = core.Portrait
	Landscape Orientation = core.Landscape

	AlignLeft       Alignment = core.AlignLeft
	AlignCenter     Alignment = core.AlignCenter
	AlignRight      Alignment = core.AlignRight
	AlignJustify    Alignment = core.AlignJustify
	AlignDistribute Alignment = core.AlignDistribute
	AlignStart      Alignment = core.AlignStart
	AlignEnd        Alignment = core.AlignEnd

	ValignTop         Valign = core.ValignTop
	ValignCenter      Valign = core.ValignCenter
	ValignBottom      Valign = core.ValignBottom
	ValignBaseline    Valign = core.ValignBaseline
	ValignSuperscript        = core.ValignSuperscript
	ValignSubscript   Valign = core.ValignSubscript

	BreakPage   BreakType = core.BreakPage
	BreakColumn BreakType = core.BreakColumn
	BreakLine   BreakType = core.BreakLine

	SectionNextPage   SectionBreakType = core.SectionNextPage
	SectionContinuous SectionBreakType = core.SectionContinuous
	SectionEvenPage   SectionBreakType = core.SectionEvenPage
	SectionOddPage    SectionBreakType = core.SectionOddPage
	SectionNextColumn SectionBreakType = core.SectionNextColumn

	HeaderFooterDefault HeaderFooterType = core.HeaderFooterDefault
	HeaderFooterFirst   HeaderFooterType = core.HeaderFooterFirst
	HeaderFooterEven    HeaderFooterType = core.HeaderFooterEven

	StyleParagraph StyleType = core.StyleParagraph
	StyleCharacter StyleType = core.StyleCharacter
	StyleTable     StyleType = core.StyleTable
	StyleNumbering StyleType = core.StyleNumbering

	BorderNone       BorderStyle = core.BorderNone
	BorderSingle     BorderStyle = core.BorderSingle
	BorderThick      BorderStyle = core.BorderThick
	BorderDouble     BorderStyle = core.BorderDouble
	BorderDotted     BorderStyle = core.BorderDotted
	BorderDashed     BorderStyle = core.BorderDashed
	BorderDotDash    BorderStyle = core.BorderDotDash
	BorderDotDotDash BorderStyle = core.BorderDotDotDash

	ShadingClear      ShadingPattern = core.ShadingClear
	ShadingSolid      ShadingPattern = core.ShadingSolid
	ShadingPercent5   ShadingPattern = core.ShadingPercent5
	ShadingPercent10  ShadingPattern = core.ShadingPercent10
	ShadingPercent20  ShadingPattern = core.ShadingPercent20
	ShadingPercent25  ShadingPattern = core.ShadingPercent25
	ShadingPercent50  ShadingPattern = core.ShadingPercent50
	ShadingDiagStripe ShadingPattern = core.ShadingDiagStripe
	ShadingHorzStripe ShadingPattern = core.ShadingHorzStripe
	ShadingVertStripe ShadingPattern = core.ShadingVertStripe

	UnderlineNone   UnderlineStyle = core.UnderlineNone
	UnderlineSingle UnderlineStyle = core.UnderlineSingle
	UnderlineWords  UnderlineStyle = core.UnderlineWords
	UnderlineDouble UnderlineStyle = core.UnderlineDouble
	UnderlineThick  UnderlineStyle = core.UnderlineThick
	UnderlineDotted UnderlineStyle = core.UnderlineDotted
	UnderlineDash   UnderlineStyle = core.UnderlineDash
	UnderlineWave   UnderlineStyle = core.UnderlineWave

	HighlightNone        Highlight = core.HighlightNone
	HighlightBlack       Highlight = core.HighlightBlack
	HighlightBlue        Highlight = core.HighlightBlue
	HighlightCyan        Highlight = core.HighlightCyan
	HighlightGreen       Highlight = core.HighlightGreen
	HighlightMagenta     Highlight = core.HighlightMagenta
	HighlightRed         Highlight = core.HighlightRed
	HighlightYellow      Highlight = core.HighlightYellow
	HighlightWhite       Highlight = core.HighlightWhite
	HighlightDarkBlue    Highlight = core.HighlightDarkBlue
	HighlightDarkCyan    Highlight = core.HighlightDarkCyan
	HighlightDarkGreen   Highlight = core.HighlightDarkGreen
	HighlightDarkMagenta Highlight = core.HighlightDarkMagenta
	HighlightDarkRed     Highlight = core.HighlightDarkRed
	HighlightDarkYellow  Highlight = core.HighlightDarkYellow
	HighlightDarkGray    Highlight = core.HighlightDarkGray
	HighlightLightGray   Highlight = core.HighlightLightGray

	TabLeft    TabAlignment = core.TabLeft
	TabCenter  TabAlignment = core.TabCenter
	TabRight   TabAlignment = core.TabRight
	TabDecimal TabAlignment = core.TabDecimal
	TabBar     TabAlignment = core.TabBar
	TabClear   TabAlignment = core.TabClear

	LeaderNone       TabLeader = core.LeaderNone
	LeaderDot        TabLeader = core.LeaderDot
	LeaderHyphen     TabLeader = core.LeaderHyphen
	LeaderUnderscore TabLeader = core.LeaderUnderscore
	LeaderMiddleDot  TabLeader = core.LeaderMiddleDot

	LineAuto    LineRule = core.LineAuto
	LineExact   LineRule = core.LineExact
	LineAtLeast LineRule = core.LineAtLeast

	WidthAuto TableWidthType = core.WidthAuto
	WidthDxa  TableWidthType = core.WidthDxa
	WidthPct  TableWidthType = core.WidthPct

	TableLayoutAuto  TableLayout = core.TableLayoutAuto
	TableLayoutFixed TableLayout = core.TableLayoutFixed

	VMergeNone     VerticalMerge = core.VMergeNone
	VMergeRestart  VerticalMerge = core.VMergeRestart
	VMergeContinue VerticalMerge = core.VMergeContinue

	FieldPage         FieldType = core.FieldPage
	FieldNumPages     FieldType = core.FieldNumPages
	FieldSectionPages FieldType = core.FieldSectionPages
	FieldSection      FieldType = core.FieldSection
	FieldDate         FieldType = core.FieldDate
	FieldTime         FieldType = core.FieldTime
	FieldTOC          FieldType = core.FieldTOC
	FieldHyperlink    FieldType = core.FieldHyperlink
	FieldStyleRef     FieldType = core.FieldStyleRef
	FieldRef          FieldType = core.FieldRef
	FieldPageRef      FieldType = core.FieldPageRef
	FieldNoteRef      FieldType = core.FieldNoteRef
	FieldSeq          FieldType = core.FieldSeq
	FieldMergedField  FieldType = core.FieldMergedField
	FieldIf           FieldType = core.FieldIf
	FieldDocProperty  FieldType = core.FieldDocProperty
	FieldSymbol       FieldType = core.FieldSymbol
	FieldFilename     FieldType = core.FieldFilename
	FieldTitle        FieldType = core.FieldTitle
	FieldAuthor       FieldType = core.FieldAuthor
	FieldCustom       FieldType = core.FieldCustom

	ImagePNG  ImageKind = core.ImagePNG
	ImageJPEG ImageKind = core.ImageJPEG
	ImageGIF  ImageKind = core.ImageGIF
	ImageWebP ImageKind = core.ImageWebP
	ImageBMP  ImageKind = core.ImageBMP
	ImageTIFF ImageKind = core.ImageTIFF
	ImageSVG  ImageKind = core.ImageSVG

	WrapInline       ImageWrap = core.WrapInline
	WrapSquare       ImageWrap = core.WrapSquare
	WrapTight        ImageWrap = core.WrapTight
	WrapThrough      ImageWrap = core.WrapThrough
	WrapTopAndBottom ImageWrap = core.WrapTopAndBottom
	WrapNone         ImageWrap = core.WrapNone

	ThemeDark1        ThemeColor = core.ThemeDark1
	ThemeLight1       ThemeColor = core.ThemeLight1
	ThemeDark2        ThemeColor = core.ThemeDark2
	ThemeLight2       ThemeColor = core.ThemeLight2
	ThemeAccent1      ThemeColor = core.ThemeAccent1
	ThemeAccent2      ThemeColor = core.ThemeAccent2
	ThemeAccent3      ThemeColor = core.ThemeAccent3
	ThemeAccent4      ThemeColor = core.ThemeAccent4
	ThemeAccent5      ThemeColor = core.ThemeAccent5
	ThemeAccent6      ThemeColor = core.ThemeAccent6
	ThemeHyperlink    ThemeColor = core.ThemeHyperlink
	ThemeFollowedLink ThemeColor = core.ThemeFollowedLink
	ThemeBackground1  ThemeColor = core.ThemeBackground1
	ThemeText1        ThemeColor = core.ThemeText1
	ThemeBackground2  ThemeColor = core.ThemeBackground2
	ThemeText2        ThemeColor = core.ThemeText2

	PageNumDecimal     PageNumberFormat = core.PageNumDecimal
	PageNumUpperRoman  PageNumberFormat = core.PageNumUpperRoman
	PageNumLowerRoman  PageNumberFormat = core.PageNumLowerRoman
	PageNumUpperLetter PageNumberFormat = core.PageNumUpperLetter
	PageNumLowerLetter PageNumberFormat = core.PageNumLowerLetter

	NotesPageBottom  NotePosition = core.NotesPageBottom
	NotesBeneathText NotePosition = core.NotesBeneathText
	NotesSectEnd     NotePosition = core.NotesSectEnd
	NotesDocEnd      NotePosition = core.NotesDocEnd
)
