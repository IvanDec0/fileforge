package core

import "time"

// Document is the in-memory WordprocessingML document model.
type Document struct {
	Metadata  Metadata
	Language  string
	Sections  []Section
	Styles    StyleSheet
	Numbering Numbering
	Footnotes []Footnote
	Endnotes  []Endnote
	Notes     NoteSettings
	Comments  []Comment
	Settings  DocumentSettings
	Theme     *Theme
	Fonts     []Font
}

// Section is a document section with its own page geometry and headers or
// footers. BreakType describes how the section starts relative to the
// previous one.
type Section struct {
	BreakType     SectionBreakType
	PageSize      PageSize
	Orientation   Orientation
	Margins       Margins
	Columns       SectionColumns
	VerticalAlign Valign
	Bidi          bool
	RTLGutter     bool
	PageNumbers   PageNumbering
	TitlePage     bool
	NoEndnote     bool
	DocGrid       *DocGrid
	HeaderDefault *HeaderFooter
	HeaderFirst   *HeaderFooter
	HeaderEven    *HeaderFooter
	FooterDefault *HeaderFooter
	FooterFirst   *HeaderFooter
	FooterEven    *HeaderFooter
	Blocks        []Block
}

// PageNumbering configures page numbering within a section.
type PageNumbering struct {
	Start            int
	HasStart         bool
	Format           PageNumberFormat
	ChapterStyle     string
	ChapterSeparator string
}

// DocGrid controls the document grid in a section.
type DocGrid struct {
	Type      string
	LinePitch Twips
	CharSpace Twips
}

// HeaderFooterType identifies a header/footer variant.
type HeaderFooterType string

const (
	HeaderFooterDefault HeaderFooterType = "default"
	HeaderFooterFirst   HeaderFooterType = "first"
	HeaderFooterEven    HeaderFooterType = "even"
)

// HeaderFooter is the content of one header or footer part.
type HeaderFooter struct {
	IsHeader bool
	Type     HeaderFooterType
	Blocks   []Block
}

// Block is a block-level body element: *Paragraph or *Table.
type Block interface{ blockMarker() }

// Paragraph is a WordprocessingML paragraph.
type Paragraph struct {
	StyleID    string
	Properties ParagraphProperties
	Content    []Inline
}

func (*Paragraph) blockMarker() {}

// RawBlock preserves an unsupported body-level XML element verbatim so it
// survives read-modify-save round trips.
type RawBlock struct {
	XML string
}

func (*RawBlock) blockMarker() {}

// RawInline preserves an unsupported paragraph-level XML element verbatim.
// Text carries a plain-text fallback for readers/renderers when one exists
// (for example OMML equations extracted from m:t runs).
type RawInline struct {
	XML  string
	Text string
}

func (*RawInline) inlineMarker() {}

// RawRunContent preserves an unsupported run child element verbatim. Text is
// an optional plain-text fallback.
type RawRunContent struct {
	XML  string
	Text string
}

func (*RawRunContent) runContentMarker() {}

// ContentControlBlock models a block-level w:sdt content control. Properties
// holds serialized non-content children (sdtPr, sdtEndPr, ...) for round-trip.
type ContentControlBlock struct {
	Properties []string
	Blocks     []Block
}

func (*ContentControlBlock) blockMarker() {}

// ContentControlInline models an inline w:sdt content control.
type ContentControlInline struct {
	Properties []string
	Content    []Inline
}

func (*ContentControlInline) inlineMarker() {}

// Inline is inline paragraph content: *Run, *Field, *Hyperlink,
// *BookmarkStart, *BookmarkEnd, *CommentRangeStart, *CommentRangeEnd.
type Inline interface{ inlineMarker() }

// ParagraphProperties controls paragraph layout and formatting.
type ParagraphProperties struct {
	KeepNext          bool
	KeepLines         bool
	PageBreakBefore   bool
	WidowControl      bool
	Numbering         *NumberingRef
	Borders           *Borders
	Shading           *Shading
	Tabs              []TabStop
	Spacing           ParagraphSpacing
	Indent            Indent
	Alignment         Alignment
	OutlineLevel      int
	HasOutlineLevel   bool
	RunProperties     *RunProperties
	Bidi              bool
	ContextualSpacing bool
	Frame             *FrameProperties
}

// ParagraphSpacing controls paragraph spacing.
type ParagraphSpacing struct {
	Before      Twips
	After       Twips
	Line        int
	LineRule    LineRule
	BeforeLines int
	AfterLines  int
	HasBefore   bool
	HasAfter    bool
	HasLine     bool
}

// Indent controls paragraph indentation.
type Indent struct {
	Left           Twips
	Right          Twips
	FirstLine      Twips
	Hanging        Twips
	LeftChars      int
	RightChars     int
	FirstLineChars int
	HasLeft        bool
	HasRight       bool
	HasFirstLine   bool
	HasHanging     bool
}

// FrameProperties describes a frame paragraph (used by drop caps etc.).
type FrameProperties struct {
	DropCap          string
	Lines            int
	Wrap             string
	HorizontalAnchor string
	VerticalAnchor   string
	XAlign           string
	YAlign           string
	X                Twips
	Y                Twips
	Width            Twips
	Height           Twips
}

// NumberingRef references a numbering instance and level.
type NumberingRef struct {
	NumID int
	Level int
}

// Run is a styled span of inline run content.
type Run struct {
	Properties RunProperties
	Content    []RunContent
	Revision   *Revision
	Deleted    bool
}

func (*Run) inlineMarker() {}

// RunContent is content inside a run: Text, Tab, Break, Image, fields refs,
// symbols and hyphenation controls.
type RunContent interface{ runContentMarker() }

// Text is literal run text.
type Text struct {
	Value string
}

func (Text) runContentMarker() {}

// Tab is a tab character. Position and Alignment select a positional tab
// (w:ptab) when Position is set.
type Tab struct {
	Position   *Twips
	Alignment  TabAlignment
	RelativeTo string
	Leader     TabLeader
}

func (Tab) runContentMarker() {}

// Break is a page, column or line break inside a run.
type Break struct {
	Type BreakType
}

func (Break) runContentMarker() {}

// NoBreakHyphen inserts a non-breaking hyphen.
type NoBreakHyphen struct{}

func (NoBreakHyphen) runContentMarker() {}

// SoftHyphen inserts an optional hyphen.
type SoftHyphen struct{}

func (SoftHyphen) runContentMarker() {}

// Symbol inserts a symbol character from a font (w:sym).
type Symbol struct {
	Font string
	Char string
}

func (Symbol) runContentMarker() {}

// FootnoteReference references a footnote ID.
type FootnoteReference struct{ ID int }

func (FootnoteReference) runContentMarker() {}

// EndnoteReference references an endnote ID.
type EndnoteReference struct{ ID int }

func (EndnoteReference) runContentMarker() {}

// CommentReference references a comment ID.
type CommentReference struct{ ID int }

func (CommentReference) runContentMarker() {}

// Footnote is one footnote entry.
type Footnote struct {
	ID      int
	Content []Block
}

// Endnote is one endnote entry.
type Endnote struct {
	ID      int
	Content []Block
}

// NoteSettings controls footnote and endnote properties.
type NoteSettings struct {
	Footnote NoteNumbering
	Endnote  NoteNumbering
}

// Comment is a Word comment anchored to a range of content.
type Comment struct {
	ID       int
	Author   string
	Initials string
	Date     time.Time
	Content  []Block
}

// RunProperties controls character formatting.
type RunProperties struct {
	StyleID       string
	Fonts         FontSet
	Bold          bool
	Italic        bool
	Caps          bool
	SmallCaps     bool
	Strike        bool
	DoubleStrike  bool
	Outline       bool
	Shadow        bool
	Emboss        bool
	Imprint       bool
	Vanish        bool
	Hidden        bool
	Color         ColorSpec
	Spacing       Twips
	Scale         int // character width scale in percent (w:w), 0 means absent
	Position      HalfPoints
	Kern          HalfPoints
	FontSize      HalfPoints
	FontSizeCS    HalfPoints
	Highlight     Highlight
	Underline     *Underline
	Shading       *Shading
	Borders       *Borders
	VerticalAlign Valign
	Language      Language
	RightToLeft   bool
	ComplexScript bool
	NoProof       bool
}

// Underline describes the w:u property.
type Underline struct {
	Style   UnderlineStyle
	Color   ColorSpec
	Present bool
}

// Language holds w:lang values.
type Language struct {
	Value    string
	EastAsia string
	Bidi     string
}

// FontSet names fonts for scripts plus optional theme references.
type FontSet struct {
	ASCII              string
	HighAnsi           string
	EastAsia           string
	ComplexScript      string
	ASCIITheme         string
	HighAnsiTheme      string
	EastAsiaTheme      string
	ComplexScriptTheme string
}

// Field is a complex or simple Word field.
type Field struct {
	Type        FieldType
	Instruction string
	Result      []Inline
	Placeholder string
	Simple      bool
	Dirty       bool
	Locked      bool
}

func (*Field) inlineMarker() {}

// Hyperlink is an external or internal link wrapping inline content.
type Hyperlink struct {
	URL     string
	Anchor  string
	Tooltip string
	History bool
	Content []Inline
}

func (*Hyperlink) inlineMarker() {}

// BookmarkStart marks the beginning of a named bookmark.
type BookmarkStart struct {
	ID   int
	Name string
}

func (*BookmarkStart) inlineMarker() {}

// BookmarkEnd marks the end of a bookmark.
type BookmarkEnd struct{ ID int }

func (*BookmarkEnd) inlineMarker() {}

// CommentRangeStart marks the start of a commented range.
type CommentRangeStart struct{ ID int }

func (*CommentRangeStart) inlineMarker() {}

// CommentRangeEnd marks the end of a commented range.
type CommentRangeEnd struct{ ID int }

func (*CommentRangeEnd) inlineMarker() {}

// Revision describes a tracked change.
type Revision struct {
	ID     string
	Author string
	Date   time.Time
}

// Table is a WordprocessingML table.
type Table struct {
	Properties TableProperties
	Grid       []Twips
	Rows       []TableRow
}

func (*Table) blockMarker() {}

// TableRow is a table row.
type TableRow struct {
	Properties TableRowProperties
	Cells      []TableCell
}

// TableCell is one cell with block content (paragraphs and nested tables).
type TableCell struct {
	Properties TableCellProperties
	Blocks     []Block
}

// TableProperties controls table-level formatting.
type TableProperties struct {
	StyleID      string
	Width        Width
	Alignment    Alignment
	Indent       Twips
	Borders      *Borders
	Shading      *Shading
	CellMargins  *CellMargins
	Layout       TableLayout
	BidiVisual   bool
	CellSpacing  Twips
	Look         TableLook
	HasWidth     bool
	HasAlignment bool
}

// TableRowProperties controls row height, header repetition and splits.
type TableRowProperties struct {
	Height     Twips
	HeightRule string
	Header     bool
	CantSplit  bool
	GridBefore int
	GridAfter  int
	Hidden     bool
	HasHeight  bool
}

// TableCellProperties controls cell width, merges, borders and shading.
type TableCellProperties struct {
	Width         Width
	GridSpan      int
	VerticalMerge VerticalMerge
	Borders       *Borders
	Shading       *Shading
	Margins       *CellMargins
	VerticalAlign Valign
	NoWrap        bool
	TextDirection string
	HasWidth      bool
}

// CellMargins holds table or cell margins.
type CellMargins struct {
	Top, Left, Bottom, Right Width
}

// TableLook captures tblLook conditional formatting flags.
type TableLook struct {
	Val         string
	FirstRow    bool
	LastRow     bool
	FirstColumn bool
	LastColumn  bool
	NoHBand     bool
	NoVBand     bool
}

// StyleType is paragraph, character, table or numbering.
type StyleType string

const (
	StyleParagraph StyleType = "paragraph"
	StyleCharacter StyleType = "character"
	StyleTable     StyleType = "table"
	StyleNumbering StyleType = "numbering"
)

// Style is one named style definition.
type Style struct {
	ID          string
	Type        StyleType
	Name        string
	BasedOn     string
	Next        string
	Link        string
	Default     bool
	Custom      bool
	QuickFormat bool
	UiPriority  int
	Run         *RunProperties
	Paragraph   *ParagraphProperties
	Table       *TableProperties
	TableCell   *TableCellProperties
	TableRow    *TableRowProperties
	Conditional []TableStyleConditional
}

// TableStyleConditional holds conditional table formatting.
type TableStyleConditional struct {
	Type      string
	Run       *RunProperties
	Paragraph *ParagraphProperties
	Table     *TableProperties
	TableCell *TableCellProperties
	TableRow  *TableRowProperties
}

// StyleDefaults holds document-wide default paragraph/run properties.
type StyleDefaults struct {
	Run       RunProperties
	Paragraph ParagraphProperties
}

// StyleSheet is the collection of document styles and defaults.
type StyleSheet struct {
	Defaults StyleDefaults
	Styles   []*Style
}

// Style returns a style by ID.
func (s *StyleSheet) Style(id string) *Style {
	if s == nil {
		return nil
	}
	for _, style := range s.Styles {
		if style.ID == id {
			return style
		}
	}
	return nil
}

// AddStyle adds or replaces a style by ID and returns it.
func (s *StyleSheet) AddStyle(style *Style) *Style {
	if style == nil {
		return nil
	}
	for i, existing := range s.Styles {
		if existing.ID == style.ID {
			s.Styles[i] = style
			return style
		}
	}
	s.Styles = append(s.Styles, style)
	return style
}

// Numbering is the document numbering definitions collection.
type Numbering struct {
	AbstractNums   []*AbstractNum
	Nums           []*Num
	PictureBullets []*PictureBullet
}

// AbstractNum defines the levels of a list.
type AbstractNum struct {
	ID             int
	NSID           string
	MultiLevelType string
	StyleLink      string
	NumStyleLink   string
	Levels         []NumberingLevel
}

// Num instantiates an abstract numbering definition.
type Num struct {
	ID             int
	AbstractNumID  int
	LevelOverrides []LevelOverride
}

// LevelOverride overrides one level of a numbering instance.
type LevelOverride struct {
	Level     int
	Start     *int
	LevelData *NumberingLevel
}

// NumberingLevel defines one list level.
type NumberingLevel struct {
	Level            int
	Start            int
	HasStart         bool
	Format           string // bullet, decimal, lowerLetter, upperLetter, lowerRoman, upperRoman, etc.
	Text             string // lvlText, e.g. "%1."
	Justification    Alignment
	Suffix           string // tab, space, nothing
	ParagraphStyleID string
	Paragraph        ParagraphProperties
	Run              *RunProperties
	Restart          int
	HasRestart       bool
	IsLegal          bool
	PictureBulletID  int
	HasPictureBullet bool
}

// PictureBullet is a picture bullet definition.
type PictureBullet struct {
	ID   int
	Data []byte
}

// DocumentSettings holds word/settings.xml properties.
type DocumentSettings struct {
	DefaultTabStop            Twips
	EvenAndOddHeaders         bool
	TrackChanges              bool
	UpdateFields              bool
	CompatibilityMode         int
	ThemeFontLanguage         string
	MirrorMargins             bool
	DoNotAutoCompressPictures bool
	CharacterSpacingControl   string
	Zoom                      int
	HasDefaultTabStop         bool
}

// Theme holds parsed theme colors and fonts.
type Theme struct {
	Colors    map[string]ColorSpec
	MajorFont ThemeFonts
	MinorFont ThemeFonts
}

// ThemeFonts names the typefaces of a theme font collection.
type ThemeFonts struct {
	Latin         string
	EastAsia      string
	ComplexScript string
}

// Font is an entry in word/fontTable.xml.
type Font struct {
	Name        string
	Family      string
	Pitch       string
	Charset     string
	Alternate   string
	Panose1     string
	Embedded    []byte
	EmbeddedKey []byte
}
