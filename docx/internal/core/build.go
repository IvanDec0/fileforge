package core

// Helper constructors and builder methods make simple document creation
// concise without hiding the underlying domain model.

// NewParagraph creates a paragraph using styleID (may be empty).
func NewParagraph(styleID string, content ...Inline) *Paragraph {
	return &Paragraph{StyleID: styleID, Content: append([]Inline(nil), content...)}
}

// AddInline appends inline content to the paragraph.
func (p *Paragraph) AddInline(inlines ...Inline) *Paragraph {
	for _, inline := range inlines {
		if inline != nil {
			p.Content = append(p.Content, inline)
		}
	}
	return p
}

// AddText appends a plain run to the paragraph.
func (p *Paragraph) AddText(text string) *Run {
	run := &Run{Content: []RunContent{Text{Value: text}}}
	p.Content = append(p.Content, run)
	return run
}

// AddRun appends an existing run to the paragraph.
func (p *Paragraph) AddRun(run *Run) *Paragraph {
	if run != nil {
		p.Content = append(p.Content, run)
	}
	return p
}

// AddHyperlink appends an external hyperlink with plain text content.
func (p *Paragraph) AddHyperlink(url, text string) *Hyperlink {
	run := &Run{Content: []RunContent{Text{Value: text}}}
	link := &Hyperlink{URL: url, Content: []Inline{run}}
	p.Content = append(p.Content, link)
	return link
}

// AddField appends a field to the paragraph.
func (p *Paragraph) AddField(field *Field) *Paragraph {
	if field != nil {
		p.Content = append(p.Content, field)
	}
	return p
}

// AddBookmark wraps content in a bookmark pair.
func (p *Paragraph) AddBookmark(id int, name string, content ...Inline) *Paragraph {
	p.Content = append(p.Content, &BookmarkStart{ID: id, Name: name})
	p.Content = append(p.Content, content...)
	p.Content = append(p.Content, &BookmarkEnd{ID: id})
	return p
}

// AddText appends literal text to a run.
func (r *Run) AddText(text string) *Run {
	if text != "" {
		r.Content = append(r.Content, Text{Value: text})
	}
	return r
}

// AddContent appends run content to a run.
func (r *Run) AddContent(items ...RunContent) *Run {
	for _, item := range items {
		if item != nil {
			r.Content = append(r.Content, item)
		}
	}
	return r
}

// AddTab appends a tab to a run.
func (r *Run) AddTab() *Run {
	r.Content = append(r.Content, Tab{})
	return r
}

// AddBreak appends a page/column/line break to a run.
func (r *Run) AddBreak(kind BreakType) *Run {
	r.Content = append(r.Content, Break{Type: kind})
	return r
}

// AddImage appends an image to a run.
func (r *Run) AddImage(img *Image) *Run {
	if img != nil {
		r.Content = append(r.Content, img)
	}
	return r
}

// NewRun creates a run with text and properties.
func NewRun(text string, props RunProperties) *Run {
	run := &Run{Properties: props}
	if text != "" {
		run.Content = []RunContent{Text{Value: text}}
	}
	return run
}

// TextRun creates a plain text run.
func TextRun(text string) *Run { return NewRun(text, RunProperties{}) }

// AddRow appends a new row of columns cells to a table and returns it.
func (t *Table) AddRow(columns int) *TableRow {
	row := TableRow{Cells: make([]TableCell, 0, columns)}
	t.Rows = append(t.Rows, row)
	return &t.Rows[len(t.Rows)-1]
}

// AddCell appends an empty cell to a row.
func (r *TableRow) AddCell(blocks ...Block) *TableCell {
	cell := TableCell{Blocks: blocks}
	r.Cells = append(r.Cells, cell)
	return &r.Cells[len(r.Cells)-1]
}

// AddBlock appends a block to a cell.
func (c *TableCell) AddBlock(blocks ...Block) *TableCell {
	c.Blocks = append(c.Blocks, blocks...)
	return c
}

// AddBlock appends a block to a section.
func (s *Section) AddBlock(blocks ...Block) *Section {
	for _, block := range blocks {
		if block != nil {
			s.Blocks = append(s.Blocks, block)
		}
	}
	return s
}

// AddStyle adds or replaces style in the sheet.
func (s *StyleSheet) Add(style *Style) *Style { return s.AddStyle(style) }

// ColorS returns the six-digit hex color string (empty when unset).
func (c ColorSpec) HexString() string {
	if !c.Set && !c.Color.Auto && c.Color == (Color{}) {
		return ""
	}
	if c.Color.Auto {
		return "auto"
	}
	return c.Color.HexString()
}

// FillColor returns a solid shading with the given fill color.
func SolidShading(fill Color) *Shading {
	return &Shading{
		Pattern: ShadingClear,
		Fill:    ColorSpec{Color: fill, Set: true},
		Present: true,
	}
}

// Border creates a single-line border with the given color and width.
func BorderSingleLine(color Color, width BorderStyle, size EighthsPoint) Border {
	return Border{
		Style: width,
		Size:  size,
		Color: ColorSpec{Color: color, Set: true},
	}
}
