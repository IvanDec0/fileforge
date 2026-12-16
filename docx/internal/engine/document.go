// Package engine orchestrates the pure-Go DOCX document lifecycle: creation,
// editing, round-trip reading, validation and deterministic serialization.
package engine

import (
	"fmt"
	"io"
	"os"
	"sort"
	"strings"
	"time"

	"fileforge-desktop/docx/internal/core"
	"fileforge-desktop/docx/internal/opc"
	"fileforge-desktop/docx/internal/wordml"
)

// Document is a mutable WordprocessingML document. Create one with New or
// open an existing package with Open. A Document is not safe for concurrent
// mutation.
type Document struct {
	model  *core.Document
	pkg    *opc.Package
	config core.Config
	err    error
}

// New creates an empty document configured by opts.
func New(opts ...core.Option) (*Document, error) {
	cfg := core.DefaultConfig()
	for _, opt := range opts {
		if opt != nil {
			opt(&cfg)
		}
	}
	return NewWithConfig(cfg)
}

// NewWithConfig validates cfg and creates an empty document.
func NewWithConfig(cfg core.Config) (*Document, error) {
	defaults := core.DefaultConfig()
	if cfg.PageSize.Width <= 0 || cfg.PageSize.Height <= 0 {
		return nil, core.NewError("new document", "page size must be positive", core.ErrInvalidOption)
	}
	if cfg.Orientation == "" {
		cfg.Orientation = core.Portrait
	}
	if cfg.Orientation != core.Portrait && cfg.Orientation != core.Landscape {
		return nil, core.NewError("new document", fmt.Sprintf("invalid orientation %q", cfg.Orientation), core.ErrInvalidOption)
	}
	if cfg.Margins.Top < 0 || cfg.Margins.Right < 0 || cfg.Margins.Bottom < 0 || cfg.Margins.Left < 0 ||
		cfg.Margins.Header < 0 || cfg.Margins.Footer < 0 || cfg.Margins.Gutter < 0 {
		return nil, core.NewError("new document", "margins must be non-negative", core.ErrInvalidOption)
	}
	if cfg.Margins == (core.Margins{}) {
		cfg.Margins = defaults.Margins
	}
	if cfg.Save == (core.SaveOptions{}) {
		cfg.Save = defaults.Save
	}
	if cfg.Open.MaxParts == 0 {
		cfg.Open = core.DefaultOpenOptions()
	}
	sectionSize := cfg.PageSize
	if cfg.Orientation == core.Landscape {
		sectionSize = core.PageSize{Width: sectionSize.Height, Height: sectionSize.Width}
	}
	model := &core.Document{
		Metadata: cfg.Metadata,
		Language: cfg.Language,
		Sections: []core.Section{{
			BreakType:   core.SectionNextPage,
			PageSize:    sectionSize,
			Orientation: cfg.Orientation,
			Margins:     cfg.Margins,
			Columns:     core.SectionColumns{Count: 1, Equal: true},
		}},
		Settings: core.DocumentSettings{
			DefaultTabStop:    core.Inches(0.5),
			HasDefaultTabStop: true,
			CompatibilityMode: 15,
		},
	}
	seedDefaultStyles(model)
	return &Document{model: model, pkg: opc.New(), config: cfg}, nil
}

// NewDocument creates a default A4 portrait document and panics only if the
// built-in defaults were invalid (they are not). It is a convenience for
// callers that do not need options.
func NewDocument() *Document {
	doc, err := New()
	if err != nil {
		panic(err)
	}
	return doc
}

func seedDefaultStyles(model *core.Document) {
	if model == nil {
		return
	}
	model.Styles.Defaults.Run = core.RunProperties{
		Fonts:    core.FontSet{ASCII: "Calibri", HighAnsi: "Calibri"},
		FontSize: core.FontSize(11),
	}
	model.Styles.Defaults.Paragraph = core.ParagraphProperties{}
	if model.Styles.Style("Normal") == nil {
		model.Styles.AddStyle(&core.Style{
			ID:      "Normal",
			Type:    core.StyleParagraph,
			Name:    "Normal",
			Default: true,
		})
	}
}

// Open parses DOCX bytes into a document. Options configure open resource
// limits and future save defaults.
func Open(data []byte, opts ...core.Option) (*Document, error) {
	cfg := core.DefaultConfig()
	for _, opt := range opts {
		if opt != nil {
			opt(&cfg)
		}
	}
	if cfg.Open.MaxParts == 0 {
		cfg.Open = core.DefaultOpenOptions()
	}
	pkg, err := opc.Open(data, cfg.Open)
	if err != nil {
		return nil, err
	}
	model, err := wordml.Read(pkg, cfg.Open)
	if err != nil {
		return nil, err
	}
	if len(model.Sections) == 0 {
		model.Sections = []core.Section{{
			BreakType:   core.SectionNextPage,
			PageSize:    core.PageA4,
			Orientation: core.Portrait,
			Margins:     core.DefaultConfig().Margins,
			Columns:     core.SectionColumns{Count: 1, Equal: true},
		}}
	}
	return &Document{model: model, pkg: pkg, config: cfg}, nil
}

// OpenFile opens a DOCX file from disk.
func OpenFile(path string, opts ...core.Option) (*Document, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, core.WrapError("open file", fmt.Errorf("%w: %v", core.ErrIO, err))
	}
	return Open(data, opts...)
}

// OpenReader reads and opens a DOCX package from r.
func OpenReader(r io.Reader, opts ...core.Option) (*Document, error) {
	if r == nil {
		return nil, core.NewError("open reader", "nil reader", core.ErrInvalidOption)
	}
	data, err := io.ReadAll(r)
	if err != nil {
		return nil, core.WrapError("open reader", fmt.Errorf("%w: %v", core.ErrIO, err))
	}
	return Open(data, opts...)
}

// Model exposes the underlying domain model for advanced use.
func (d *Document) Model() *core.Document {
	if d == nil {
		return nil
	}
	return d.model
}

// Err returns the first recorded error, if any.
func (d *Document) Err() error {
	if d == nil {
		return core.NewError("document", "nil document", core.ErrInvalidState)
	}
	return d.err
}

// Metadata returns a copy of the document metadata.
func (d *Document) Metadata() core.Metadata {
	if d == nil || d.model == nil {
		return core.Metadata{}
	}
	return d.model.Metadata
}

// SetMetadata replaces the document metadata.
func (d *Document) SetMetadata(meta core.Metadata) {
	if d != nil && d.model != nil {
		d.model.Metadata = meta
	}
}

func (d *Document) SetTitle(v string) {
	if d != nil && d.model != nil {
		d.model.Metadata.Title = v
	}
}
func (d *Document) SetSubject(v string) {
	if d != nil && d.model != nil {
		d.model.Metadata.Subject = v
	}
}
func (d *Document) SetCreator(v string) {
	if d != nil && d.model != nil {
		d.model.Metadata.Creator = v
	}
}
func (d *Document) SetAuthor(v string) { d.SetCreator(v) }
func (d *Document) SetKeywords(v string) {
	if d != nil && d.model != nil {
		d.model.Metadata.Keywords = v
	}
}
func (d *Document) SetDescription(v string) {
	if d != nil && d.model != nil {
		d.model.Metadata.Description = v
	}
}
func (d *Document) SetCategory(v string) {
	if d != nil && d.model != nil {
		d.model.Metadata.Category = v
	}
}
func (d *Document) SetLanguage(v string) {
	if d != nil && d.model != nil {
		d.model.Language = v
		d.model.Metadata.Language = v
	}
}

// SectionCount returns the number of sections.
func (d *Document) SectionCount() int {
	if d == nil || d.model == nil {
		return 0
	}
	return len(d.model.Sections)
}

// Section returns a pointer to the 1-based? No: 0-based section index.
func (d *Document) Section(index int) *core.Section {
	if d == nil || d.model == nil || index < 0 || index >= len(d.model.Sections) {
		return nil
	}
	return &d.model.Sections[index]
}

// DefaultSection returns the first section.
func (d *Document) DefaultSection() *core.Section { return d.Section(0) }

// AddSection appends a section that inherits page geometry, margins and
// columns from the preceding section, with the given break type (nextPage
// when empty).
func (d *Document) AddSection(breakType core.SectionBreakType) *core.Section {
	if d == nil || d.model == nil {
		return nil
	}
	if breakType == "" {
		breakType = core.SectionNextPage
	}
	section := core.Section{
		BreakType:   breakType,
		PageSize:    core.PageA4,
		Orientation: core.Portrait,
		Margins:     core.DefaultConfig().Margins,
		Columns:     core.SectionColumns{Count: 1, Equal: true},
	}
	if len(d.model.Sections) > 0 {
		prev := d.model.Sections[len(d.model.Sections)-1]
		section.PageSize = prev.PageSize
		section.Orientation = prev.Orientation
		section.Margins = prev.Margins
		section.Columns = prev.Columns
		section.PageNumbers = prev.PageNumbers
		section.DocGrid = prev.DocGrid
	}
	d.model.Sections = append(d.model.Sections, section)
	return &d.model.Sections[len(d.model.Sections)-1]
}

// EnsureSection returns the last section, creating a default one if needed.
func (d *Document) EnsureSection() *core.Section {
	if len(d.model.Sections) == 0 {
		cfg := d.config
		d.model.Sections = append(d.model.Sections, core.Section{
			BreakType:   core.SectionNextPage,
			PageSize:    cfg.PageSize,
			Orientation: cfg.Orientation,
			Margins:     cfg.Margins,
			Columns:     core.SectionColumns{Count: 1, Equal: true},
		})
	}
	return &d.model.Sections[len(d.model.Sections)-1]
}

// Sections exposes sections as a slice (modifying via Section/AddSection is
// preferred).
func (d *Document) Sections() []core.Section {
	if d == nil || d.model == nil {
		return nil
	}
	return d.model.Sections
}

// Blocks flattens the blocks of every section in document order.
func (d *Document) Blocks() []core.Block {
	if d == nil || d.model == nil {
		return nil
	}
	var blocks []core.Block
	for i := range d.model.Sections {
		blocks = append(blocks, d.model.Sections[i].Blocks...)
	}
	return blocks
}

func flattenContentControlBlocks(blocks []core.Block) []core.Block {
	var out []core.Block
	for _, block := range blocks {
		if control, ok := block.(*core.ContentControlBlock); ok {
			if control == nil {
				continue
			}
			out = append(out, flattenContentControlBlocks(control.Blocks)...)
			continue
		}
		out = append(out, block)
	}
	return out
}

// Paragraphs returns every top-level paragraph across sections, traversing
// block content controls transparently.
func (d *Document) Paragraphs() []*core.Paragraph {
	var paragraphs []*core.Paragraph
	for _, block := range flattenContentControlBlocks(d.Blocks()) {
		if p, ok := block.(*core.Paragraph); ok {
			paragraphs = append(paragraphs, p)
		}
	}
	return paragraphs
}

// Tables returns every top-level table across sections, traversing block
// content controls transparently.
func (d *Document) Tables() []*core.Table {
	var tables []*core.Table
	for _, block := range flattenContentControlBlocks(d.Blocks()) {
		if t, ok := block.(*core.Table); ok {
			tables = append(tables, t)
		}
	}
	return tables
}

// AddParagraph appends a paragraph to the last section.
func (d *Document) AddParagraph(styleID string, content ...core.Inline) *core.Paragraph {
	if d == nil || d.model == nil {
		return nil
	}
	p := core.NewParagraph(styleID, content...)
	section := d.EnsureSection()
	section.Blocks = append(section.Blocks, p)
	return p
}

// AddParagraphTo appends a paragraph to a specific section.
func (d *Document) AddParagraphTo(sectionIndex int, styleID string, content ...core.Inline) *core.Paragraph {
	section := d.Section(sectionIndex)
	if section == nil {
		return nil
	}
	p := core.NewParagraph(styleID, content...)
	section.Blocks = append(section.Blocks, p)
	return p
}

// AddTable appends a table of the given dimensions to the last section.
func (d *Document) AddTable(rows, cols int) *core.Table {
	if rows < 0 || cols < 0 {
		return nil
	}
	table := NewTable(rows, cols)
	section := d.EnsureSection()
	section.Blocks = append(section.Blocks, table)
	return table
}

// AddTableTo appends a table to a specific section.
func (d *Document) AddTableTo(sectionIndex, rows, cols int) *core.Table {
	section := d.Section(sectionIndex)
	if section == nil || rows < 0 || cols < 0 {
		return nil
	}
	table := NewTable(rows, cols)
	section.Blocks = append(section.Blocks, table)
	return table
}

// AddBlock appends a block to the last section.
func (d *Document) AddBlock(block core.Block) {
	if d == nil || d.model == nil || block == nil {
		return
	}
	section := d.EnsureSection()
	section.Blocks = append(section.Blocks, block)
}

// NewTable creates a table with rows/cols empty cells and a matching grid.
func NewTable(rows, cols int) *core.Table {
	table := &core.Table{}
	if cols > 0 {
		table.Grid = make([]core.Twips, cols)
		for i := range table.Grid {
			table.Grid[i] = core.Inches(1)
		}
	}
	for r := 0; r < rows; r++ {
		row := core.TableRow{Cells: make([]core.TableCell, cols)}
		for c := 0; c < cols; c++ {
			row.Cells[c].Blocks = []core.Block{&core.Paragraph{}}
		}
		table.Rows = append(table.Rows, row)
	}
	return table
}

// Styles exposes the document style sheet.
func (d *Document) Styles() *core.StyleSheet {
	if d == nil || d.model == nil {
		return nil
	}
	return &d.model.Styles
}

// AddStyle adds or replaces a style by ID.
func (d *Document) AddStyle(style *core.Style) *core.Style {
	sheet := d.Styles()
	if sheet == nil {
		return nil
	}
	return sheet.AddStyle(style)
}

// Style returns a style by ID.
func (d *Document) Style(id string) *core.Style {
	sheet := d.Styles()
	if sheet == nil {
		return nil
	}
	return sheet.Style(id)
}

// Numbering exposes the numbering collection.
func (d *Document) Numbering() *core.Numbering {
	if d == nil || d.model == nil {
		return nil
	}
	return &d.model.Numbering
}

// CreateAbstractNumbering allocates and appends a new abstract numbering
// definition with the next available ID.
func (d *Document) CreateAbstractNumbering() *core.AbstractNum {
	numbering := d.Numbering()
	if numbering == nil {
		return nil
	}
	next := 0
	for _, abs := range numbering.AbstractNums {
		if abs != nil && abs.ID >= next {
			next = abs.ID + 1
		}
	}
	abs := &core.AbstractNum{ID: next, MultiLevelType: "hybridMultilevel"}
	numbering.AbstractNums = append(numbering.AbstractNums, abs)
	return abs
}

// CreateNumberingInstance allocates and appends a numbering instance that
// references abstractID.
func (d *Document) CreateNumberingInstance(abstractID int) *core.Num {
	numbering := d.Numbering()
	if numbering == nil {
		return nil
	}
	next := 1
	for _, num := range numbering.Nums {
		if num != nil && num.ID >= next {
			next = num.ID + 1
		}
	}
	num := &core.Num{ID: next, AbstractNumID: abstractID}
	numbering.Nums = append(numbering.Nums, num)
	return num
}

// AddFootnote appends a footnote with the next available ID.
func (d *Document) AddFootnote(content ...core.Block) int {
	if d == nil || d.model == nil {
		return 0
	}
	next := 1
	for _, note := range d.model.Footnotes {
		if note.ID >= next {
			next = note.ID + 1
		}
	}
	d.model.Footnotes = append(d.model.Footnotes, core.Footnote{ID: next, Content: content})
	return next
}

// AddEndnote appends an endnote with the next available ID.
func (d *Document) AddEndnote(content ...core.Block) int {
	if d == nil || d.model == nil {
		return 0
	}
	next := 1
	for _, note := range d.model.Endnotes {
		if note.ID >= next {
			next = note.ID + 1
		}
	}
	d.model.Endnotes = append(d.model.Endnotes, core.Endnote{ID: next, Content: content})
	return next
}

// AddComment appends a comment with the next available ID.
func (d *Document) AddComment(author, initials string, date time.Time, content ...core.Block) int {
	if d == nil || d.model == nil {
		return 0
	}
	next := 0
	for _, comment := range d.model.Comments {
		if comment.ID >= next {
			next = comment.ID + 1
		}
	}
	d.model.Comments = append(d.model.Comments, core.Comment{
		ID: next, Author: author, Initials: initials, Date: date, Content: content,
	})
	return next
}

// NewImage inspects image bytes and builds an inline image sized at 96 DPI.
func NewImage(data []byte) (*core.Image, error) {
	if len(data) == 0 {
		return nil, core.NewError("new image", "image data is empty", core.ErrInvalidOption)
	}
	kind := wordml.SniffImageKind(data, "")
	pw, ph, _ := wordml.ImageDimensions(kind, data)
	img := &core.Image{
		Kind:        kind,
		Data:        append([]byte(nil), data...),
		PixelWidth:  pw,
		PixelHeight: ph,
	}
	if pw > 0 && ph > 0 {
		img.Width = core.EMU(int64(pw) * core.EMUPerPixel96)
		img.Height = core.EMU(int64(ph) * core.EMUPerPixel96)
	}
	return img, nil
}

// Validate checks document invariants without serializing.
func (d *Document) Validate() error {
	if d == nil || d.model == nil {
		return core.NewError("validate", "nil document", core.ErrInvalidState)
	}
	if d.model.Metadata.Title != "" && len(d.model.Metadata.Title) > 32767 {
		return core.NewError("validate", "metadata title exceeds package limit", core.ErrInvalidDocument)
	}
	for i := range d.model.Sections {
		section := &d.model.Sections[i]
		if section.PageSize.Width < 0 || section.PageSize.Height < 0 {
			return core.NewError("validate", fmt.Sprintf("section %d has negative page size", i+1), core.ErrInvalidDocument)
		}
		if section.PageSize.Width > 0 && section.PageSize.Width < 100 || section.PageSize.Height > 0 && section.PageSize.Height < 100 {
			return core.NewError("validate", fmt.Sprintf("section %d page size is implausibly small", i+1), core.ErrInvalidDocument)
		}
		if section.Margins.Top < 0 || section.Margins.Right < 0 || section.Margins.Bottom < 0 || section.Margins.Left < 0 {
			return core.NewError("validate", fmt.Sprintf("section %d has negative margins", i+1), core.ErrInvalidDocument)
		}
		if err := validateBlocks(section.Blocks); err != nil {
			return err
		}
	}
	for _, note := range d.model.Footnotes {
		if note.ID <= 0 {
			return core.NewError("validate", "footnote id must be positive", core.ErrInvalidDocument)
		}
	}
	for _, note := range d.model.Endnotes {
		if note.ID <= 0 {
			return core.NewError("validate", "endnote id must be positive", core.ErrInvalidDocument)
		}
	}
	return nil
}

func validateBlocks(blocks []core.Block) error {
	for _, block := range blocks {
		switch b := block.(type) {
		case *core.Paragraph:
			if b == nil {
				return core.NewError("validate", "nil paragraph", core.ErrInvalidDocument)
			}
			if err := validateInlines(b.Content); err != nil {
				return err
			}
		case *core.Table:
			if b == nil {
				return core.NewError("validate", "nil table", core.ErrInvalidDocument)
			}
			for _, row := range b.Rows {
				for _, cell := range row.Cells {
					if err := validateBlocks(cell.Blocks); err != nil {
						return err
					}
				}
			}
		case *core.RawBlock:
			if b == nil || strings.TrimSpace(b.XML) == "" {
				return core.NewError("validate", "raw block XML is empty", core.ErrInvalidDocument)
			}
		case *core.ContentControlBlock:
			if b == nil {
				return core.NewError("validate", "nil content control", core.ErrInvalidDocument)
			}
			if err := validateBlocks(b.Blocks); err != nil {
				return err
			}
		case nil:
			return core.NewError("validate", "nil block", core.ErrInvalidDocument)
		default:
			return core.NewError("validate", fmt.Sprintf("unsupported block type %T", block), core.ErrInvalidDocument)
		}
	}
	return nil
}

func validateInlines(inlines []core.Inline) error {
	for _, inline := range inlines {
		switch item := inline.(type) {
		case *core.Run:
			if item == nil {
				continue
			}
			for _, content := range item.Content {
				switch c := content.(type) {
				case *core.Image:
					if c == nil || len(c.Data) == 0 {
						return core.NewError("validate", "image has no data", core.ErrInvalidDocument)
					}
				case *core.RawRunContent:
					if c == nil || strings.TrimSpace(c.XML) == "" {
						return core.NewError("validate", "raw run XML is empty", core.ErrInvalidDocument)
					}
				}
			}
		case *core.Field:
			if item != nil {
				if err := validateInlines(item.Result); err != nil {
					return err
				}
			}
		case *core.Hyperlink:
			if item != nil {
				if err := validateInlines(item.Content); err != nil {
					return err
				}
			}
		case *core.ContentControlInline:
			if item != nil {
				if err := validateInlines(item.Content); err != nil {
					return err
				}
			}
		case *core.RawInline:
			if item == nil || strings.TrimSpace(item.XML) == "" {
				return core.NewError("validate", "raw inline XML is empty", core.ErrInvalidDocument)
			}
		}
	}
	return nil
}

// Bytes serializes the document to a DOCX package.
func (d *Document) Bytes() ([]byte, error) {
	if d == nil || d.model == nil {
		return nil, core.NewError("bytes", "nil document", core.ErrInvalidState)
	}
	if d.err != nil {
		return nil, d.err
	}
	if err := d.Validate(); err != nil {
		return nil, err
	}
	pkg := d.pkg
	if pkg == nil {
		pkg = opc.New()
	}
	if err := wordml.WriteParts(pkg, d.model); err != nil {
		return nil, err
	}
	data, err := pkg.Write(d.config.Save)
	if err != nil {
		return nil, err
	}
	d.pkg = pkg
	return data, nil
}

// WriteTo writes the DOCX package bytes to w, implementing io.WriterTo.
func (d *Document) WriteTo(w io.Writer) (int64, error) {
	if w == nil {
		return 0, core.NewError("write", "nil writer", core.ErrInvalidOption)
	}
	data, err := d.Bytes()
	if err != nil {
		return 0, err
	}
	n, err := w.Write(data)
	if err != nil {
		return int64(n), core.WrapError("write", fmt.Errorf("%w: %v", core.ErrIO, err))
	}
	return int64(n), nil
}

// Save writes the document to path, replacing any existing file.
func (d *Document) Save(path string) error {
	if strings.TrimSpace(path) == "" {
		return core.NewError("save", "path is empty", core.ErrInvalidOption)
	}
	data, err := d.Bytes()
	if err != nil {
		return err
	}
	if err := os.WriteFile(path, data, 0o644); err != nil {
		return core.WrapError("save", fmt.Errorf("%w: %v", core.ErrIO, err))
	}
	return nil
}

// SaveFile is an alias for Save.
func (d *Document) SaveFile(path string) error { return d.Save(path) }

// SaveOptions returns the package save options in effect.
func (d *Document) SaveOptions() core.SaveOptions { return d.config.Save }

// SetDeterministicOutput toggles deterministic ZIP timestamps.
func (d *Document) SetDeterministicOutput(enabled bool) {
	if d != nil {
		d.config.Save.Deterministic = enabled
	}
}

// Package returns the underlying OPC package after opening or saving.
func (d *Document) Package() *opc.Package {
	if d == nil {
		return nil
	}
	return d.pkg
}

// SortStyles sorts the document styles by ID for deterministic output callers.
func (d *Document) SortStyles() {
	if d == nil || d.model == nil {
		return
	}
	sort.SliceStable(d.model.Styles.Styles, func(i, j int) bool {
		if d.model.Styles.Styles[i] == nil || d.model.Styles.Styles[j] == nil {
			return false
		}
		return d.model.Styles.Styles[i].ID < d.model.Styles.Styles[j].ID
	})
}
