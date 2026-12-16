// DOCX export for the canonical document model.
//
// The exporter writes a real WordprocessingML package through the standalone
// FileForge docx library: headings use Heading 1..3 styles, lists use real
// Word numbering definitions (abstractNum/num), tables are real w:tbl
// elements with merged cells and repeated header rows, footnotes are real
// word/footnotes.xml entries with superscript references, and header/footer
// page placeholders use PAGE/NUMPAGES fields.
//
// Phase 2 settings map as follows:
//   - the table of contents is a real TOC field written to word/document.xml.
//     Word and LibreOffice do not populate a TOC field when they open a
//     document: the reader must update the field (Word: right-click the field
//     and choose "Update Field", or press F9; LibreOffice: Tools > Update >
//     Indexes and Tables) before the entries appear;
//   - section numbering uses the same NumberHeadings pass as the Markdown
//     exporter, so both formats print identical numbers;
//   - footnote marks become real superscript footnote references and their
//     texts are stored in word/footnotes.xml;
//   - the cover page gets its own section with an empty header and footer, so
//     the running header starts with the body. The next-page section break
//     that ends the cover is the page break: content starts on page 2;
//   - the TOC title uses the registered "TOCHeading" style, which is not a
//     Heading style, so Word does not list the title inside its own TOC;
//   - highlight colors become arbitrary run shading (w:shd), not the fixed
//     Word highlight palette; the code mark also uses run shading and the
//     monospace font;
//   - list items carry real numbering references (numPr) and Word numbering
//     definitions; task list items remain checkbox glyph runs.
package document

import (
	"bytes"
	"encoding/base64"
	"errors"
	"fmt"
	"image"
	_ "image/gif"
	_ "image/jpeg"
	_ "image/png"
	"math"
	"strings"
	"time"

	docx "fileforge-desktop/docx"
)

// Twips are 1/20 of a point and 1/1440 of an inch; Word stores page geometry
// in them.
const (
	twipsPerInch = 1440.0
	twipsPerMM   = 56.69291338582677

	// docxIndentStep is one list or blockquote nesting step (0.5 inch).
	docxIndentStep = 720
	// docxHangingIndent pulls the first line of a list item left of its body.
	docxHangingIndent = 360

	listBulletStyleID = "ListBullet"
	listNumberStyleID = "ListNumber"
	docxBulletGlyph   = "• "
	docxUncheckedBox  = "☐ "
	docxCheckedBox    = "☒ "

	docxHeaderStyle = "Header"
	docxFooterStyle = "Footer"

	// docxTOCHeadingStyleID is the registered style of the table of contents
	// title. It looks like a heading but is not a Heading style, so the TOC
	// field does not list the title inside its own table.
	docxTOCHeadingStyleID = "TOCHeading"
)

// Cover page spacing, in twips (1440 per inch). The title starts well below
// the top margin and the author block sits in the lower half of the page.
const (
	docxCoverTitleBefore   = 3600
	docxCoverTitleAfter    = 480
	docxCoverSubtitleAfter = 1440
	docxCoverAuthorBefore  = 1440
	docxCoverAuthorAfter   = 240
	docxCoverDateAfter     = 0
	docxTOCTitleBefore     = 0
	docxTOCTitleAfter      = 240
)

// Font names used for the three document font families. The bundled UI
// offers a family choice, not a font picker.
const (
	docxFontSans  = "Noto Sans"
	docxFontSerif = "Noto Serif"
	docxFontMono  = "Noto Sans Mono"
)

var (
	docxMutedColor = docx.MustHex("595959")
	docxLinkColor  = docx.MustHex("0563C1")
	docxCodeFill   = docx.MustHex("F2F2F2")
	docxHeaderFill = docx.MustHex("E7EBF0")
	docxRuleColor  = docx.MustHex("A0A0A0")
)

// DOCX exports the document as a Word .docx package.
func (d *Document) DOCX() ([]byte, error) {
	doc, err := d.buildDOCX()
	if err != nil {
		return nil, err
	}
	data, err := doc.Bytes()
	if err != nil {
		return nil, fmt.Errorf("document: docx export: write package: %w", err)
	}
	return data, nil
}

// buildDOCX assembles the docx document model. It is separate from DOCX so
// tests can run validation on the built document.
func (d *Document) buildDOCX() (*docx.Document, error) {
	if d == nil {
		return nil, errors.New("document: nil document")
	}
	if err := d.Validate(); err != nil {
		return nil, err
	}

	settings := d.Settings.Normalized()

	doc, err := docx.New()
	if err != nil {
		return nil, fmt.Errorf("document: docx export: create document: %w", err)
	}
	if settings.Title != "" {
		doc.SetTitle(settings.Title)
	}

	font := docxFontName(settings.FontFamily)
	styles := doc.Styles()
	styles.Defaults.Run.Fonts = docx.FontSet{ASCII: font, HighAnsi: font}
	styles.Defaults.Run.FontSize = docx.FontSize(settings.FontSizePT)

	section := doc.DefaultSection()
	if err := applySectionSettings(section, settings); err != nil {
		return nil, err
	}

	addListStyles(doc)
	if settings.TableOfContents.Enabled {
		addTOCHeadingStyle(doc)
	}
	addDocumentStyles(doc, settings)

	renderer := &docxRenderer{
		doc:               doc,
		settings:          settings,
		monoFont:          docxFontMono,
		lineSpacing:       int(math.Round(settings.LineHeight * 240)),
		contentWidthTwips: contentWidthTwips(settings),
		numberSections:    settings.SectionNumbering,
		footnoteNumber:    make(map[string]int),
	}
	if renderer.numberSections {
		renderer.sectionNumbers = sectionNumberList{numbers: NumberHeadings(d)}
	}

	// The cover owns the first section. A next-page section break at its end is
	// Word's page break and starts the body section on page 2; the body section
	// is the one that carries the running header and footer.
	bodySectionIndex := 0
	if settings.Cover.Enabled {
		target := sectionTarget{doc: doc, index: bodySectionIndex}
		if err := renderer.renderCover(target, settings.Cover); err != nil {
			return nil, err
		}
		added := doc.AddSection(docx.SectionNextPage)
		if added == nil {
			return nil, errors.New("document: docx export: body section")
		}
		bodySectionIndex = doc.SectionCount() - 1
		if err := applySectionSettings(added, settings); err != nil {
			return nil, err
		}
		section = added
	}

	bodyTarget := sectionTarget{doc: doc, index: bodySectionIndex}
	if settings.TableOfContents.Enabled {
		if err := renderer.renderTableOfContents(bodyTarget, settings.TableOfContents); err != nil {
			return nil, err
		}
	}

	if err := renderer.renderBlocks(bodyTarget, d.Content.Content, blockContext{}); err != nil {
		return nil, err
	}

	// A .docx body must not be empty; Word rejects a package with no block.
	hasBlocks := false
	for index := 0; index < doc.SectionCount(); index++ {
		if s := doc.Section(index); s != nil && len(s.Blocks) > 0 {
			hasBlocks = true
			break
		}
	}
	if !hasBlocks {
		if p := bodyTarget.addParagraph(renderer, blockContext{}, ""); p == nil {
			return nil, errors.New("document: docx export: empty document")
		}
	}

	if err := renderer.renderSectionParts(section); err != nil {
		return nil, err
	}

	if err := doc.Validate(); err != nil {
		return nil, fmt.Errorf("document: docx export: invalid package: %w", err)
	}
	return doc, nil
}

// addDocumentStyles registers the built-in paragraph and character styles
// used by exported documents. Word recognizes these IDs for headings, cover
// pages, captions, headers, footers and the TOC title.
func addDocumentStyles(doc *docx.Document, settings Settings) {
	normal := doc.Style("Normal")
	_ = normal
	headingSizes := []float64{16, 14, 12}
	for level := 0; level < 3; level++ {
		style := &docx.Style{
			ID:          fmt.Sprintf("Heading%d", level+1),
			Type:        docx.StyleParagraph,
			Name:        fmt.Sprintf("Heading %d", level+1),
			BasedOn:     "Normal",
			Next:        "Normal",
			QuickFormat: true,
			UiPriority:  9,
			Run: &docx.RunProperties{
				Bold:     true,
				Color:    docx.ColorSpec{Color: docx.MustHex("2F5496"), Set: true},
				FontSize: docx.FontSize(headingSizes[level]),
			},
			Paragraph: &docx.ParagraphProperties{
				OutlineLevel:    level,
				HasOutlineLevel: true,
				KeepNext:        true,
			},
		}
		doc.AddStyle(style)
	}
	doc.AddStyle(&docx.Style{
		ID: "Title", Type: docx.StyleParagraph, Name: "Title", BasedOn: "Normal",
		Run: &docx.RunProperties{
			Bold:     true,
			FontSize: docx.FontSize(28),
			Color:    docx.ColorSpec{Color: docx.MustHex("2F5496"), Set: true},
		},
	})
	doc.AddStyle(&docx.Style{
		ID: "Subtitle", Type: docx.StyleParagraph, Name: "Subtitle", BasedOn: "Normal",
		Run: &docx.RunProperties{
			Italic:   true,
			FontSize: docx.FontSize(14),
			Color:    docx.ColorSpec{Color: docxMutedColor, Set: true},
		},
	})
	doc.AddStyle(&docx.Style{
		ID: "Caption", Type: docx.StyleParagraph, Name: "caption", BasedOn: "Normal",
		Run: &docx.RunProperties{
			Italic:   true,
			FontSize: docx.FontSize(9),
			Color:    docx.ColorSpec{Color: docxMutedColor, Set: true},
		},
	})
	doc.AddStyle(&docx.Style{
		ID: docxHeaderStyle, Type: docx.StyleParagraph, Name: "header", BasedOn: "Normal",
		Run: &docx.RunProperties{FontSize: docx.FontSize(9), Color: docx.ColorSpec{Color: docxMutedColor, Set: true}},
	})
	doc.AddStyle(&docx.Style{
		ID: docxFooterStyle, Type: docx.StyleParagraph, Name: "footer", BasedOn: "Normal",
		Run: &docx.RunProperties{FontSize: docx.FontSize(9), Color: docx.ColorSpec{Color: docxMutedColor, Set: true}},
	})
	doc.AddStyle(&docx.Style{
		ID: "TableGrid", Type: docx.StyleTable, Name: "Table Grid", BasedOn: "TableNormal",
		Table: &docx.TableProperties{
			Borders: &docx.Borders{
				Top:       docx.Border{Style: docx.BorderSingle, Size: 4, Color: docx.ColorSpec{Color: docx.Black, Set: true}},
				Left:      docx.Border{Style: docx.BorderSingle, Size: 4, Color: docx.ColorSpec{Color: docx.Black, Set: true}},
				Bottom:    docx.Border{Style: docx.BorderSingle, Size: 4, Color: docx.ColorSpec{Color: docx.Black, Set: true}},
				Right:     docx.Border{Style: docx.BorderSingle, Size: 4, Color: docx.ColorSpec{Color: docx.Black, Set: true}},
				InsideH:   docx.Border{Style: docx.BorderSingle, Size: 4, Color: docx.ColorSpec{Color: docx.Black, Set: true}},
				InsideV:   docx.Border{Style: docx.BorderSingle, Size: 4, Color: docx.ColorSpec{Color: docx.Black, Set: true}},
				HasInside: true,
			},
		},
	})
	doc.AddStyle(&docx.Style{
		ID: "FootnoteReference", Type: docx.StyleCharacter, Name: "footnote reference",
		Run: &docx.RunProperties{VerticalAlign: docx.ValignSuperscript},
	})
}

// addListStyles registers the list paragraph styles. Numbered and bulleted
// list paragraphs also carry real Word numbering references.
func addListStyles(doc *docx.Document) {
	for _, style := range []struct {
		id   string
		name string
	}{
		{id: listBulletStyleID, name: "List Bullet"},
		{id: listNumberStyleID, name: "List Number"},
	} {
		doc.AddStyle(&docx.Style{
			ID:      style.id,
			Type:    docx.StyleParagraph,
			Name:    style.name,
			BasedOn: "Normal",
			Paragraph: &docx.ParagraphProperties{
				Indent: docx.Indent{
					Left:       docx.Twips(docxIndentStep),
					Hanging:    docx.Twips(docxHangingIndent),
					HasLeft:    true,
					HasHanging: true,
				},
			},
		})
	}
}

// addTOCHeadingStyle registers the style of the table of contents title. It
// reads as a heading but is not a Heading style and carries no outline level,
// so the TOC field does not list the title inside its own table.
func addTOCHeadingStyle(doc *docx.Document) {
	doc.AddStyle(&docx.Style{
		ID:      docxTOCHeadingStyleID,
		Type:    docx.StyleParagraph,
		Name:    "TOC Heading",
		BasedOn: "Normal",
		Run:     &docx.RunProperties{Bold: true, FontSize: docx.FontSize(16)},
		Paragraph: &docx.ParagraphProperties{
			Spacing: docx.ParagraphSpacing{
				Before:    docx.Twips(docxTOCTitleBefore),
				After:     docx.Twips(docxTOCTitleAfter),
				HasBefore: true,
				HasAfter:  true,
			},
		},
	})
}

// applySectionSettings copies the document page settings onto a section. Both
// the cover section and the body section get the same geometry, so the cover
// has no page-layout surprise on screen or in print.
func applySectionSettings(section *docx.Section, settings Settings) error {
	if section == nil {
		return errors.New("document: docx export: nil section")
	}
	page := docxPageSize(settings.PageSize)
	width, height := page.Width, page.Height
	section.Orientation = ""
	if strings.EqualFold(settings.Orientation, "landscape") {
		width, height = height, width
		section.Orientation = docx.Landscape
	}
	section.PageSize = docx.PageSize{Width: width, Height: height}
	section.Margins.Top = mmToTwips(settings.MarginsMM.Top)
	section.Margins.Right = mmToTwips(settings.MarginsMM.Right)
	section.Margins.Bottom = mmToTwips(settings.MarginsMM.Bottom)
	section.Margins.Left = mmToTwips(settings.MarginsMM.Left)
	return nil
}

func docxFontName(family string) string {
	switch strings.ToLower(strings.TrimSpace(family)) {
	case "serif":
		return docxFontSerif
	case "mono":
		return docxFontMono
	default:
		return docxFontSans
	}
}

func docxPageSize(pageSize string) docx.PageSize {
	switch strings.ToLower(strings.TrimSpace(pageSize)) {
	case "letter":
		return docx.PageLetter
	case "legal":
		return docx.PageLegal
	default:
		return docx.PageA4
	}
}

func mmToTwips(mm float64) docx.Twips {
	return docx.Twips(int(math.Round(mm * twipsPerMM)))
}

// contentWidthTwips is the usable text width: page width minus both margins,
// with the page dimensions swapped for landscape.
func contentWidthTwips(settings Settings) int {
	page := docxPageSize(settings.PageSize)
	width := int(page.Width)
	if strings.EqualFold(settings.Orientation, "landscape") && width < int(page.Height) {
		width = int(page.Height)
	}
	content := width - int(mmToTwips(settings.MarginsMM.Left)) - int(mmToTwips(settings.MarginsMM.Right))
	if content <= 0 {
		return width - 2*int(mmToTwips(DefaultMargins.Left))
	}
	return content
}

// blockTarget receives rendered blocks. It abstracts document sections,
// header/footer content and table cells.
type blockTarget interface {
	blocks() *[]docx.Block
	addParagraph(r *docxRenderer, ctx blockContext, style string) *docx.Paragraph
	addTable(r *docxRenderer, rows, cols int) *docx.Table
}

type sectionTarget struct {
	doc   *docx.Document
	index int
}

func (t sectionTarget) blocks() *[]docx.Block {
	section := t.doc.Section(t.index)
	if section == nil {
		return nil
	}
	return &section.Blocks
}

func (t sectionTarget) addParagraph(r *docxRenderer, ctx blockContext, style string) *docx.Paragraph {
	blocks := t.blocks()
	if blocks == nil {
		return nil
	}
	paragraph := r.newParagraph(ctx, style)
	if paragraph == nil {
		return nil
	}
	*blocks = append(*blocks, paragraph)
	return paragraph
}

func (t sectionTarget) addTable(r *docxRenderer, rows, cols int) *docx.Table {
	blocks := t.blocks()
	if blocks == nil || rows < 0 || cols < 0 {
		return nil
	}
	table := &docx.Table{}
	if cols > 0 {
		table.Grid = make([]docx.Twips, cols)
		for i := range table.Grid {
			table.Grid[i] = docx.Twips(r.contentWidthTwips / cols)
		}
	}
	for i := 0; i < rows; i++ {
		row := docx.TableRow{Cells: make([]docx.TableCell, 0, cols)}
		for j := 0; j < cols; j++ {
			row.Cells = append(row.Cells, docx.TableCell{Blocks: []docx.Block{&docx.Paragraph{}}})
		}
		table.Rows = append(table.Rows, row)
	}
	*blocks = append(*blocks, table)
	return table
}

type sliceTarget struct {
	blocksPtr *[]docx.Block
}

func (t sliceTarget) blocks() *[]docx.Block { return t.blocksPtr }
func (t sliceTarget) addParagraph(r *docxRenderer, ctx blockContext, style string) *docx.Paragraph {
	paragraph := r.newParagraph(ctx, style)
	if paragraph == nil {
		return nil
	}
	*t.blocksPtr = append(*t.blocksPtr, paragraph)
	return paragraph
}
func (t sliceTarget) addTable(r *docxRenderer, rows, cols int) *docx.Table {
	table := &docx.Table{}
	if cols > 0 {
		table.Grid = make([]docx.Twips, cols)
		for i := range table.Grid {
			table.Grid[i] = docx.Twips(r.contentWidthTwips / cols)
		}
	}
	for i := 0; i < rows; i++ {
		row := docx.TableRow{Cells: make([]docx.TableCell, 0, cols)}
		for j := 0; j < cols; j++ {
			row.Cells = append(row.Cells, docx.TableCell{Blocks: []docx.Block{&docx.Paragraph{}}})
		}
		table.Rows = append(table.Rows, row)
	}
	*t.blocksPtr = append(*t.blocksPtr, table)
	return table
}

type cellTarget struct {
	cell *docx.TableCell
}

func (t cellTarget) blocks() *[]docx.Block { return &t.cell.Blocks }
func (t cellTarget) addParagraph(r *docxRenderer, ctx blockContext, style string) *docx.Paragraph {
	paragraph := r.newParagraph(ctx, style)
	if paragraph == nil {
		return nil
	}
	t.cell.Blocks = append(t.cell.Blocks, paragraph)
	return paragraph
}
func (t cellTarget) addTable(r *docxRenderer, rows, cols int) *docx.Table {
	table := &docx.Table{}
	for i := 0; i < rows; i++ {
		row := docx.TableRow{Cells: make([]docx.TableCell, 0, cols)}
		for j := 0; j < cols; j++ {
			row.Cells = append(row.Cells, docx.TableCell{Blocks: []docx.Block{&docx.Paragraph{}}})
		}
		table.Rows = append(table.Rows, row)
	}
	t.cell.Blocks = append(t.cell.Blocks, table)
	return table
}

// blockContext carries the inherited formatting of the block being rendered.
type blockContext struct {
	// listLevel is 1-based inside a list, 0 outside.
	listLevel  int
	quoteDepth int
	// bold is set for a table's header row.
	bold bool
	// defaultAlign is used when a block has no textAlign of its own.
	defaultAlign docx.Alignment

	// marker is prefixed to this paragraph only (a task list item's glyph or
	// empty marker paragraph before a block that cannot carry inline content).
	marker    string
	listStyle string
	// listNumID enables real Word numbering on paragraphs at listLevel-1.
	listNumID int
}

type inlineContext struct {
	bold   bool
	italic bool
	color  *docx.Color
}

type runFormat struct {
	bold      bool
	italic    bool
	underline bool
	strike    bool
	font      string
	color     *docx.Color
	shading   *docx.Shading
}

type listNumberingState struct {
	bulletAbstractID  int
	orderedAbstractID int
}

type docxRenderer struct {
	doc               *docx.Document
	settings          Settings
	monoFont          string
	lineSpacing       int
	contentWidthTwips int

	// numberSections turns settings.SectionNumbering into a "1.2" prefix on
	// every heading paragraph. sectionNumbers is the shared pre-pass result.
	numberSections bool
	sectionNumbers sectionNumberList
	listNumbering  listNumberingState

	// footnoteNumber maps a footnote text to its word/footnotes.xml ID.
	footnoteNumber map[string]int
}

func (r *docxRenderer) renderBlocks(target blockTarget, nodes []Node, ctx blockContext) error {
	for _, node := range nodes {
		if err := r.renderBlock(target, node, ctx); err != nil {
			return err
		}
	}
	return nil
}

func (r *docxRenderer) renderBlock(target blockTarget, node Node, ctx blockContext) error {
	switch node.Type {
	case "paragraph":
		return r.renderParagraph(target, node, ctx, docxParagraphStyle(node), "")
	case "heading":
		level := headingLevel(node)
		prefix := ""
		if r.numberSections {
			if number, ok := r.sectionNumbers.next(); ok {
				prefix = number + " "
			}
		}
		return r.renderParagraph(target, node, ctx, "Heading"+fmt.Sprint(level), prefix)
	case "bulletList", "orderedList", "taskList":
		return r.renderList(target, node, ctx)
	case "blockquote":
		nested := ctx
		nested.quoteDepth++
		return r.renderBlocks(target, node.Content, nested)
	case "codeBlock":
		return r.renderCodeBlock(target, node, ctx)
	case "horizontalRule":
		return r.renderHorizontalRule(target, ctx)
	case "pageBreak":
		return r.renderPageBreak(target, ctx)
	case "image":
		return r.renderImage(target, node, ctx)
	case "table":
		return r.renderTable(target, node, ctx)
	default:
		return fmt.Errorf("document: docx export: cannot export node type %q", node.Type)
	}
}

// docxParagraphStyle maps the model's named paragraph style to the closest
// built-in Word style. "lead" reads as a subtitle and "caption" as a caption;
// "normal" and an empty style keep the default body paragraph.
func docxParagraphStyle(node Node) string {
	style, _, _ := stringAttr(node.Attrs, "style")
	switch strings.ToLower(strings.TrimSpace(style)) {
	case "lead":
		return "Subtitle"
	case "caption":
		return "Caption"
	default:
		return ""
	}
}

func (r *docxRenderer) newParagraph(ctx blockContext, style string) *docx.Paragraph {
	if style == "" {
		style = ctx.listStyle
	}
	paragraph := &docx.Paragraph{StyleID: style}

	left := ctx.listLevel*docxIndentStep + ctx.quoteDepth*docxIndentStep
	if left > 0 {
		paragraph.Properties.Indent.Left = docx.Twips(left)
		paragraph.Properties.Indent.HasLeft = true
	}
	if ctx.marker != "" || ctx.listLevel > 0 {
		paragraph.Properties.Indent.Hanging = docx.Twips(docxHangingIndent)
		paragraph.Properties.Indent.HasHanging = true
	}
	if ctx.listNumID > 0 {
		level := ctx.listLevel - 1
		if level < 0 {
			level = 0
		}
		paragraph.Properties.Numbering = &docx.NumberingRef{NumID: ctx.listNumID, Level: level}
	}
	if r.lineSpacing > 0 {
		paragraph.Properties.Spacing.Line = r.lineSpacing
		paragraph.Properties.Spacing.LineRule = docx.LineAuto
		paragraph.Properties.Spacing.HasLine = true
	}
	return paragraph
}

func (r *docxRenderer) renderParagraph(target blockTarget, node Node, ctx blockContext, style, prefix string) error {
	paragraph := target.addParagraph(r, ctx, style)
	if paragraph == nil {
		return fmt.Errorf("document: docx export: add paragraph")
	}

	align := ctx.defaultAlign
	if value, ok := textAlign(node.Attrs); ok {
		align = value
	}
	paragraph.Properties.Alignment = align

	if ctx.marker != "" {
		r.writePlain(paragraph, ctx.marker, baseFormat(ctx))
	}
	if prefix != "" {
		r.writePlain(paragraph, prefix, baseFormat(ctx))
	}
	return r.renderInline(paragraph, node.Content, baseInline(ctx))
}

// ensureListNumbering creates the shared bullet and decimal abstract numbering
// definitions on first use.
func (r *docxRenderer) ensureListNumbering(ordered bool) (abstractID int) {
	if ordered {
		if r.listNumbering.orderedAbstractID > 0 {
			// IDs start at 0; 0 is valid. Track initialized flag separately
			// via the presence of an abstract definition.
		}
	}
	for _, abs := range r.doc.Numbering().AbstractNums {
		if abs == nil {
			continue
		}
		if ordered && abs.NSID == "fileforge-ordered" {
			return abs.ID
		}
		if !ordered && abs.NSID == "fileforge-bullet" {
			return abs.ID
		}
	}
	abs := r.doc.CreateAbstractNumbering()
	abs.MultiLevelType = "hybridMultilevel"
	levels := make([]docx.NumberingLevel, 0, 9)
	bulletGlyphs := []string{"•", "◦", "▪"}
	orderedFormats := []string{"decimal", "lowerLetter", "lowerRoman"}
	for level := 0; level < 9; level++ {
		left := docx.Twips((level + 1) * docxIndentStep)
		hanging := docx.Twips(docxHangingIndent)
		levelDef := docx.NumberingLevel{
			Level: level, Start: 1, HasStart: true,
			Format:        "bullet",
			Text:          bulletGlyphs[level%len(bulletGlyphs)],
			Suffix:        "tab",
			Justification: docx.AlignLeft,
			Paragraph: docx.ParagraphProperties{
				Indent: docx.Indent{Left: left, Hanging: hanging, HasLeft: true, HasHanging: true},
			},
		}
		if ordered {
			abs.NSID = "fileforge-ordered"
			levelDef.Format = orderedFormats[level%len(orderedFormats)]
			levelDef.Text = fmt.Sprintf("%%%d.", level+1)
		} else {
			abs.NSID = "fileforge-bullet"
		}
		levels = append(levels, levelDef)
	}
	abs.Levels = levels
	return abs.ID
}

func (r *docxRenderer) newOrderedListInstance(abstractID, level, start int) int {
	num := r.doc.CreateNumberingInstance(abstractID)
	if num == nil {
		return 0
	}
	if start != 1 {
		s := start
		num.LevelOverrides = append(num.LevelOverrides, docx.LevelOverride{Level: level, Start: &s})
	}
	return num.ID
}

func (r *docxRenderer) renderList(target blockTarget, list Node, ctx blockContext) error {
	level := ctx.listLevel + 1
	style := listBulletStyleID
	if list.Type == "orderedList" {
		style = listNumberStyleID
	}

	numID := 0
	switch list.Type {
	case "orderedList":
		abstractID := r.ensureListNumbering(true)
		numID = r.newOrderedListInstance(abstractID, level-1, orderedListStart(list))
	case "bulletList":
		abstractID := r.ensureListNumbering(false)
		num := r.doc.CreateNumberingInstance(abstractID)
		if num != nil {
			numID = num.ID
		}
	}

	number := orderedListStart(list)
	for index, item := range list.Content {
		marker := ""
		if list.Type == "taskList" {
			marker = taskItemMarker(item)
		}
		itemCtx := ctx
		itemCtx.listLevel = level
		itemCtx.listStyle = style
		itemCtx.marker = ""
		itemCtx.listNumID = numID
		itemCtx.defaultAlign = docx.AlignLeft

		first := true
		for _, child := range item.Content {
			if isListBlock(child.Type) {
				if err := r.renderBlock(target, child, itemCtx); err != nil {
					return err
				}
				continue
			}

			childCtx := itemCtx
			childCtx.marker = ""
			if first {
				if child.Type != "paragraph" {
					// The marker (or numbered list item) needs a paragraph of
					// its own before a block that cannot carry inline runs.
					if err := r.renderMarkerParagraph(target, marker, itemCtx); err != nil {
						return err
					}
				} else if marker != "" {
					childCtx.marker = marker
				}
				first = false
			}
			if err := r.renderBlock(target, child, childCtx); err != nil {
				return err
			}
		}

		if len(item.Content) == 0 {
			if err := r.renderMarkerParagraph(target, marker, itemCtx); err != nil {
				return err
			}
		}
		_ = number
		_ = index
	}

	return nil
}

func (r *docxRenderer) renderMarkerParagraph(target blockTarget, marker string, ctx blockContext) error {
	ctx.marker = marker
	paragraph := target.addParagraph(r, ctx, ctx.listStyle)
	if paragraph == nil {
		return fmt.Errorf("document: docx export: marker paragraph")
	}
	if marker == "" && ctx.listNumID == 0 {
		return nil
	}
	r.writePlain(paragraph, marker, baseFormat(ctx))
	return nil
}

func taskItemMarker(item Node) string {
	if checked, _, _ := boolAttr(item.Attrs, "checked"); checked {
		return docxCheckedBox
	}
	return docxUncheckedBox
}

func (r *docxRenderer) renderCodeBlock(target blockTarget, node Node, ctx blockContext) error {
	var code strings.Builder
	for _, child := range node.Content {
		if child.Type != "text" {
			return fmt.Errorf("document: docx export: code block content must be text, got %q", child.Type)
		}
		code.WriteString(child.Text)
	}

	paragraph := target.addParagraph(r, ctx, "")
	if paragraph == nil {
		return fmt.Errorf("document: docx export: code block")
	}
	paragraph.Properties.Shading = &docx.Shading{
		Pattern: docx.ShadingClear,
		Fill:    docx.ColorSpec{Color: docxCodeFill, Set: true},
		Present: true,
	}

	text := strings.TrimSuffix(code.String(), "\n")
	if text == "" {
		return nil
	}
	r.writePlain(paragraph, text, runFormat{font: r.monoFont, shading: docx.SolidShading(docxCodeFill)})
	return nil
}

func (r *docxRenderer) renderHorizontalRule(target blockTarget, ctx blockContext) error {
	paragraph := target.addParagraph(r, ctx, "")
	if paragraph == nil {
		return fmt.Errorf("document: docx export: horizontal rule")
	}
	paragraph.Properties.Borders = &docx.Borders{
		Bottom: docx.Border{
			Style: docx.BorderSingle,
			Size:  6,
			Color: docx.ColorSpec{Color: docxRuleColor, Set: true},
		},
	}
	return nil
}

func (r *docxRenderer) renderPageBreak(target blockTarget, ctx blockContext) error {
	paragraph := target.addParagraph(r, ctx, "")
	if paragraph == nil {
		return fmt.Errorf("document: docx export: page break")
	}
	paragraph.Content = append(paragraph.Content, &docx.Run{Content: []docx.RunContent{docx.Break{Type: docx.BreakPage}}})
	return nil
}

// renderCover writes the cover page. The cover owns the first section and the
// caller ends it with a next-page section break, which is the page break that
// starts the body on page 2. No header or footer is created here, so the cover
// section renders them empty while the body section carries the running text.
func (r *docxRenderer) renderCover(target blockTarget, cover CoverSettings) error {
	if err := r.addCoverParagraph(target, cover.Title, "Title", docx.AlignCenter, docxCoverTitleBefore, docxCoverTitleAfter); err != nil {
		return err
	}
	if err := r.addCoverParagraph(target, cover.Subtitle, "Subtitle", docx.AlignCenter, 0, docxCoverSubtitleAfter); err != nil {
		return err
	}
	if err := r.addCoverParagraph(target, cover.Author, "", docx.AlignCenter, docxCoverAuthorBefore, docxCoverAuthorAfter); err != nil {
		return err
	}
	return r.addCoverParagraph(target, cover.Date, "", docx.AlignCenter, 0, docxCoverDateAfter)
}

func (r *docxRenderer) addCoverParagraph(target blockTarget, text, style string, align docx.Alignment, before, after int) error {
	if text == "" {
		return nil
	}
	paragraph := target.addParagraph(r, blockContext{}, style)
	if paragraph == nil {
		return fmt.Errorf("document: docx export: cover paragraph")
	}
	paragraph.Properties.Alignment = align
	paragraph.Properties.Spacing = docx.ParagraphSpacing{
		Before:    docx.Twips(before),
		After:     docx.Twips(after),
		HasBefore: true,
		HasAfter:  true,
	}
	r.writePlain(paragraph, text, runFormat{})
	return nil
}

// renderTableOfContents writes the TOC title and a real Word TOC field. The
// field carries the "TOC \o "1-N" \h \z \u" instruction, so Word and
// LibreOffice build the entries and page numbers when the reader updates it.
func (r *docxRenderer) renderTableOfContents(target blockTarget, toc TOCSettings) error {
	title := target.addParagraph(r, blockContext{}, docxTOCHeadingStyleID)
	if title == nil {
		return fmt.Errorf("document: docx export: TOC title")
	}
	title.Properties.Spacing = docx.ParagraphSpacing{
		Before:    docx.Twips(docxTOCTitleBefore),
		After:     docx.Twips(docxTOCTitleAfter),
		HasBefore: true,
		HasAfter:  true,
	}
	r.writePlain(title, toc.Title, runFormat{})

	paragraph := target.addParagraph(r, blockContext{}, "")
	if paragraph == nil {
		return fmt.Errorf("document: docx export: TOC field")
	}
	maxLevel := toc.MaxLevel
	if maxLevel < MinTOCMaxLevel || maxLevel > MaxTOCMaxLevel {
		maxLevel = DefaultTOCMaxLevel
	}
	paragraph.AddField(&docx.Field{
		Type:        docx.FieldTOC,
		Instruction: fmt.Sprintf(`TOC \o "1-%d" \h \z \u`, maxLevel),
	})
	return nil
}

func (r *docxRenderer) renderImage(target blockTarget, node Node, ctx blockContext) error {
	data, kind, naturalWidth, naturalHeight, isWebP, err := decodeDocxImage(node)
	if err != nil {
		return err
	}
	widthInches, heightInches := r.imageSize(node, naturalWidth, naturalHeight, isWebP)

	paragraph := target.addParagraph(r, ctx, "")
	if paragraph == nil {
		return fmt.Errorf("document: docx export: image paragraph")
	}
	paragraph.Properties.Alignment = docx.AlignCenter

	img := &docx.Image{
		Kind:        kind,
		Data:        data,
		PixelWidth:  naturalWidth,
		PixelHeight: naturalHeight,
		Width:       docx.EMUFromTwips(docx.Inches(widthInches)),
		Height:      docx.EMUFromTwips(docx.Inches(heightInches)),
	}
	if alt, _, _ := stringAttr(node.Attrs, "alt"); alt != "" {
		img.AltText = alt
	}
	paragraph.Content = append(paragraph.Content, &docx.Run{Content: []docx.RunContent{img}})
	return nil
}

// decodeDocxImage decodes an image data URL into bytes and reports the
// intrinsic pixel size. PNG, JPEG, GIF and WebP are embedded in their native
// format; the docx library sniffs image kinds and dimensions without external
// dependencies.
func decodeDocxImage(node Node) ([]byte, docx.ImageKind, int, int, bool, error) {
	src, _, _ := stringAttr(node.Attrs, "src")
	mime, payload, err := splitDataURL(src)
	if err != nil {
		return nil, "", 0, 0, false, fmt.Errorf("document: docx export: image src %v", err)
	}
	data, err := decodeBase64(payload)
	if err != nil {
		return nil, "", 0, 0, false, fmt.Errorf("document: docx export: image src is not valid base64: %w", err)
	}

	var kind docx.ImageKind
	isWebP := false
	switch mime {
	case "image/png":
		kind = docx.ImagePNG
	case "image/jpeg", "image/jpg":
		kind = docx.ImageJPEG
	case "image/gif":
		kind = docx.ImageGIF
	case "image/webp":
		kind = docx.ImageWebP
		isWebP = true
	default:
		return nil, "", 0, 0, false, fmt.Errorf("document: docx export: unsupported image type %q", mime)
	}

	img, err := docx.NewImage(data)
	if err != nil {
		return nil, "", 0, 0, false, fmt.Errorf("document: docx export: decode image: %w", err)
	}
	width, height := img.PixelWidth, img.PixelHeight
	if width <= 0 || height <= 0 {
		config, _, decodeErr := image.DecodeConfig(bytes.NewReader(data))
		if decodeErr != nil {
			return nil, "", 0, 0, false, fmt.Errorf("document: docx export: decode image: %w", decodeErr)
		}
		width, height = config.Width, config.Height
	}
	return data, kind, width, height, isWebP, nil
}

// imageSize fits the image to the text column without upscaling it. The
// node's width attribute, when present, selects the display width in pixels
// at 96 DPI. WebP images without an explicit width fall back to 6 inches.
func (r *docxRenderer) imageSize(node Node, naturalWidth, naturalHeight int, isWebP bool) (float64, float64) {
	maxInches := float64(r.contentWidthTwips) / twipsPerInch

	var widthInches float64
	var heightInches float64
	switch {
	case naturalWidth > 0 && naturalHeight > 0:
		widthInches = float64(naturalWidth) / 96.0
		heightInches = float64(naturalHeight) / 96.0
	default:
		widthInches = 6.0
		heightInches = 4.5
	}

	if isWebP {
		widthInches = 6.0
		if naturalWidth > 0 && naturalHeight > 0 {
			heightInches = widthInches * float64(naturalHeight) / float64(naturalWidth)
		}
	}

	if width, present, err := intAttr(node.Attrs, "width"); err == nil && present && width > 0 {
		widthInches = float64(width) / 96.0
		if naturalWidth > 0 && naturalHeight > 0 {
			heightInches = widthInches * float64(naturalHeight) / float64(naturalWidth)
		}
	}

	if widthInches > maxInches && widthInches > 0 {
		heightInches *= maxInches / widthInches
		widthInches = maxInches
	}
	if widthInches <= 0 {
		widthInches = maxInches
	}
	if heightInches <= 0 {
		heightInches = widthInches * 0.75
	}
	return widthInches, heightInches
}

func (r *docxRenderer) renderTable(target blockTarget, node Node, ctx blockContext) error {
	placements, width, err := planTable(node)
	if err != nil {
		return err
	}

	table := &docx.Table{}
	table.Properties.StyleID = "TableGrid"
	table.Properties.Width = docx.Width{Type: docx.WidthDxa, Twips: docx.Twips(r.contentWidthTwips)}
	table.Properties.HasWidth = true
	table.Grid = make([]docx.Twips, width)
	for i := range table.Grid {
		table.Grid[i] = docx.Twips(r.contentWidthTwips / width)
	}

	// Physical rows include vertical-merge continuation cells so the table
	// grid stays valid for Word.
	type mergeState struct {
		span      int
		remaining int
	}
	active := make(map[int]mergeState)
	for rowIndex, row := range placements {
		byColumn := make(map[int]cellPlacement, len(row))
		for _, placement := range row {
			byColumn[placement.column] = placement
		}
		nextActive := make(map[int]mergeState)
		tableRow := docx.TableRow{}
		if rowIndex == 0 {
			tableRow.Properties.Header = true
		}
		for column := 0; column < width; {
			if placement, ok := byColumn[column]; ok {
				span := colspan(placement.node)
				rowspanValue := rowspan(placement.node)
				cell := docx.TableCell{}
				cell.Properties.GridSpan = span
				if rowspanValue > 1 {
					cell.Properties.VerticalMerge = docx.VMergeRestart
					nextActive[column] = mergeState{span: span, remaining: rowspanValue - 1}
				}
				if rowIndex == 0 {
					cell.Properties.Shading = docx.SolidShading(docxHeaderFill)
				}
				cellCtx := blockContext{bold: rowIndex == 0}
				if align, ok := cellAlignment(placement.node.Attrs); ok {
					cellCtx.defaultAlign = align
				}
				cellTarget := cellTarget{cell: &cell}
				if err := r.renderBlocks(cellTarget, placement.node.Content, cellCtx); err != nil {
					return err
				}
				if len(cell.Blocks) == 0 {
					cell.Blocks = append(cell.Blocks, &docx.Paragraph{})
				}
				tableRow.Cells = append(tableRow.Cells, cell)
				column += span
				continue
			}
			if state, ok := active[column]; ok {
				cell := docx.TableCell{}
				cell.Properties.GridSpan = state.span
				cell.Properties.VerticalMerge = docx.VMergeContinue
				cell.Blocks = []docx.Block{&docx.Paragraph{}}
				if state.remaining > 1 {
					nextActive[column] = mergeState{span: state.span, remaining: state.remaining - 1}
				}
				tableRow.Cells = append(tableRow.Cells, cell)
				column += state.span
				continue
			}
			// Empty grid position (rare malformed/manual table shapes).
			cell := docx.TableCell{Blocks: []docx.Block{&docx.Paragraph{}}}
			if rowIndex == 0 {
				cell.Properties.Shading = docx.SolidShading(docxHeaderFill)
			}
			tableRow.Cells = append(tableRow.Cells, cell)
			column++
		}
		table.Rows = append(table.Rows, tableRow)
		active = nextActive
	}
	blocks := target.blocks()
	if blocks != nil {
		*blocks = append(*blocks, table)
	}
	return nil
}

type cellPlacement struct {
	node   Node
	column int
}

// planTable computes which grid column every model cell starts at, applying
// colspan and rowspan exactly like the Markdown exporter's carry grid. A row
// whose cells do not fit the grid is rejected instead of losing content.
func planTable(node Node) ([][]cellPlacement, int, error) {
	rows := node.Content
	width := 0
	for _, row := range rows {
		columns := 0
		for _, cell := range row.Content {
			columns += colspan(cell)
		}
		if columns > width {
			width = columns
		}
	}
	if width == 0 {
		return nil, 0, errors.New("document: docx export: table has no columns")
	}

	carry := make([]int, width)
	placements := make([][]cellPlacement, 0, len(rows))

	for rowIndex, row := range rows {
		carried := append([]int(nil), carry...)
		column := 0
		rowPlacements := make([]cellPlacement, 0, len(row.Content))

		for cellIndex, cell := range row.Content {
			for column < width && carry[column] > 0 {
				column++
			}
			span := colspan(cell)
			if column >= width || column+span > width {
				return nil, 0, fmt.Errorf(
					"document: docx export: table cell %d in row %d does not fit the table grid",
					cellIndex+1, rowIndex+1)
			}

			rowspanValue := rowspan(cell)
			if rowspanValue > len(rows)-rowIndex {
				return nil, 0, fmt.Errorf(
					"document: docx export: table cell %d in row %d spans past the last row",
					cellIndex+1, rowIndex+1)
			}

			rowPlacements = append(rowPlacements, cellPlacement{node: cell, column: column})
			if rowspanValue > 1 {
				for offset := 0; offset < span; offset++ {
					carry[column+offset] = rowspanValue - 1
				}
			}
			column += span
		}

		placements = append(placements, rowPlacements)
		for index := range carry {
			if carried[index] > 0 {
				carry[index]--
			}
		}
	}

	return placements, width, nil
}

func (r *docxRenderer) renderInline(paragraph *docx.Paragraph, nodes []Node, ctx inlineContext) error {
	for _, node := range nodes {
		switch node.Type {
		case "text":
			if err := r.renderText(paragraph, node, ctx); err != nil {
				return err
			}
		case "hardBreak":
			paragraph.Content = append(paragraph.Content, &docx.Run{Content: []docx.RunContent{docx.Break{Type: docx.BreakLine}}})
		default:
			return fmt.Errorf("document: docx export: cannot export inline node type %q", node.Type)
		}
	}
	return nil
}

func (r *docxRenderer) renderText(paragraph *docx.Paragraph, node Node, ctx inlineContext) error {
	if node.Text == "" {
		return nil
	}
	format := r.runFormat(node.Marks, ctx)
	if link, ok := findMark(node.Marks, "link"); ok {
		href, _, _ := stringAttr(link.Attrs, "href")
		run := r.newRun(node.Text, format)
		paragraph.Content = append(paragraph.Content, &docx.Hyperlink{
			URL:     href,
			Content: []docx.Inline{run},
		})
	} else {
		paragraph.Content = append(paragraph.Content, r.newRun(node.Text, format))
	}

	if note, ok := findMark(node.Marks, "footnote"); ok {
		if err := r.addFootnoteReference(paragraph, note); err != nil {
			return err
		}
	}
	return nil
}

// addFootnoteReference records a real Word footnote in word/footnotes.xml
// and appends a superscript reference run. Identical note texts share one
// footnote number, matching the Markdown exporter's [^n] references.
func (r *docxRenderer) addFootnoteReference(paragraph *docx.Paragraph, mark Mark) error {
	text, _, _ := stringAttr(mark.Attrs, "text")
	text = strings.TrimSpace(text)
	if r.footnoteNumber == nil {
		r.footnoteNumber = make(map[string]int)
	}
	id, ok := r.footnoteNumber[text]
	if !ok {
		body := &docx.Paragraph{}
		body.AddText(text)
		id = r.doc.AddFootnote(body)
		r.footnoteNumber[text] = id
	}
	paragraph.Content = append(paragraph.Content, &docx.Run{
		Properties: docx.RunProperties{
			StyleID:       "FootnoteReference",
			VerticalAlign: docx.ValignSuperscript,
		},
		Content: []docx.RunContent{docx.FootnoteReference{ID: id}},
	})
	return nil
}

func (r *docxRenderer) runFormat(marks []Mark, ctx inlineContext) runFormat {
	format := runFormat{bold: ctx.bold, italic: ctx.italic, color: ctx.color}

	for _, mark := range marks {
		switch mark.Type {
		case "bold":
			format.bold = true
		case "italic":
			format.italic = true
		case "underline":
			format.underline = true
		case "strike":
			format.strike = true
		case "code":
			format.font = r.monoFont
			format.shading = docx.SolidShading(docxCodeFill)
		case "highlight":
			color, _, _ := stringAttr(mark.Attrs, "color")
			fill, ok := parseHexColor(color)
			if !ok {
				fill = docx.MustHex("FFFF00")
			}
			format.shading = docx.SolidShading(fill)
		case "textStyle":
			color, _, _ := stringAttr(mark.Attrs, "color")
			if parsed, ok := parseHexColor(color); ok {
				format.color = &parsed
			}
		}
	}

	// A link stays blue and underlined, whatever other marks say.
	if containsMark(marks, "link") {
		color := docxLinkColor
		format.color = &color
		format.underline = true
	}
	return format
}

func (r *docxRenderer) newRun(text string, format runFormat) *docx.Run {
	props := docx.RunProperties{
		Bold:    format.bold,
		Italic:  format.italic,
		Strike:  format.strike,
		Shading: format.shading,
	}
	if format.underline {
		props.Underline = &docx.Underline{Style: docx.UnderlineSingle, Present: true}
	}
	if format.font != "" {
		props.Fonts = docx.FontSet{ASCII: format.font, HighAnsi: format.font}
	}
	if format.color != nil {
		props.Color = docx.ColorSpec{Color: *format.color, Set: true}
	}
	return &docx.Run{
		Properties: props,
		Content:    []docx.RunContent{docx.Text{Value: text}},
	}
}

func (r *docxRenderer) writePlain(paragraph *docx.Paragraph, text string, format runFormat) {
	if text == "" {
		return
	}
	paragraph.Content = append(paragraph.Content, r.newRun(text, format))
}

func baseFormat(ctx blockContext) runFormat {
	format := runFormat{bold: ctx.bold, italic: ctx.quoteDepth > 0}
	if ctx.quoteDepth > 0 {
		color := docxMutedColor
		format.color = &color
	}
	return format
}

func baseInline(ctx blockContext) inlineContext {
	inline := inlineContext{bold: ctx.bold, italic: ctx.quoteDepth > 0}
	if ctx.quoteDepth > 0 {
		color := docxMutedColor
		inline.color = &color
	}
	return inline
}

// renderSectionParts builds the header and footer from the settings text.
// {page} and {pages} become real Word fields so they update when printed.
func (r *docxRenderer) renderSectionParts(section *docx.Section) error {
	if section == nil {
		return nil
	}
	if r.settings.HeaderText != "" {
		header := &docx.HeaderFooter{IsHeader: true, Type: docx.HeaderFooterDefault}
		target := sliceTarget{blocksPtr: &header.Blocks}
		paragraph := target.addParagraph(r, blockContext{}, docxHeaderStyle)
		if paragraph == nil {
			return fmt.Errorf("document: docx export: header paragraph")
		}
		if err := r.writeTemplate(paragraph, r.settings.HeaderText); err != nil {
			return err
		}
		section.HeaderDefault = header
	}
	if r.settings.FooterText != "" {
		footer := &docx.HeaderFooter{IsHeader: false, Type: docx.HeaderFooterDefault}
		target := sliceTarget{blocksPtr: &footer.Blocks}
		paragraph := target.addParagraph(r, blockContext{}, docxFooterStyle)
		if paragraph == nil {
			return fmt.Errorf("document: docx export: footer paragraph")
		}
		if err := r.writeTemplate(paragraph, r.settings.FooterText); err != nil {
			return err
		}
		section.FooterDefault = footer
	}
	return nil
}

func (r *docxRenderer) writeTemplate(paragraph *docx.Paragraph, template string) error {
	remaining := template
	for {
		start := strings.IndexByte(remaining, '{')
		if start < 0 {
			r.writePlain(paragraph, remaining, runFormat{})
			return nil
		}
		end := strings.IndexByte(remaining[start:], '}')
		if end < 0 {
			r.writePlain(paragraph, remaining, runFormat{})
			return nil
		}
		end += start

		r.writePlain(paragraph, remaining[:start], runFormat{})

		name := remaining[start+1 : end]
		switch name {
		case "page":
			paragraph.AddField(&docx.Field{Type: docx.FieldPage, Instruction: "PAGE"})
		case "pages":
			paragraph.AddField(&docx.Field{Type: docx.FieldNumPages, Instruction: "NUMPAGES"})
		case "title":
			r.writePlain(paragraph, r.settings.Title, runFormat{})
		case "date":
			r.writePlain(paragraph, time.Now().Format("2006-01-02"), runFormat{})
		default:
			r.writePlain(paragraph, remaining[start:end+1], runFormat{})
		}
		remaining = remaining[end+1:]
	}
}

// textAlign reads a paragraph or heading's alignment. TipTap stores it as
// textAlign in the node attributes.
func textAlign(attrs map[string]any) (docx.Alignment, bool) {
	value, present, err := stringAttr(attrs, "textAlign")
	if err != nil || !present {
		return docx.AlignLeft, false
	}
	return parseAlignment(value)
}

// cellAlignment reads a table cell's alignment attribute.
func cellAlignment(attrs map[string]any) (docx.Alignment, bool) {
	value, present, err := stringAttr(attrs, "alignment")
	if err != nil || !present {
		return docx.AlignLeft, false
	}
	return parseAlignment(value)
}

func parseAlignment(value string) (docx.Alignment, bool) {
	switch strings.ToLower(strings.TrimSpace(value)) {
	case "left", "start":
		return docx.AlignLeft, true
	case "center":
		return docx.AlignCenter, true
	case "right", "end":
		return docx.AlignRight, true
	case "justify":
		return docx.AlignJustify, true
	default:
		return docx.AlignLeft, false
	}
}

func findMark(marks []Mark, markType string) (Mark, bool) {
	for _, mark := range marks {
		if mark.Type == markType {
			return mark, true
		}
	}
	return Mark{}, false
}

// parseHexColor accepts #RGB and #RRGGBB, the forms TipTap writes.
func parseHexColor(value string) (docx.Color, bool) {
	value = strings.TrimSpace(value)
	if !strings.HasPrefix(value, "#") {
		return docx.Color{}, false
	}
	digits := value[1:]

	switch len(digits) {
	case 3:
		var expanded [6]byte
		for index := 0; index < 3; index++ {
			expanded[index*2] = digits[index]
			expanded[index*2+1] = digits[index]
		}
		digits = string(expanded[:])
	case 6:
	default:
		return docx.Color{}, false
	}

	var red, green, blue uint8
	channels := []*uint8{&red, &green, &blue}
	for index := 0; index < 3; index++ {
		high, ok := hexNibble(digits[index*2])
		if !ok {
			return docx.Color{}, false
		}
		low, ok := hexNibble(digits[index*2+1])
		if !ok {
			return docx.Color{}, false
		}
		*channels[index] = high<<4 | low
	}
	return docx.RGB(red, green, blue), true
}

func hexNibble(value byte) (uint8, bool) {
	switch {
	case value >= '0' && value <= '9':
		return value - '0', true
	case value >= 'a' && value <= 'f':
		return value - 'a' + 10, true
	case value >= 'A' && value <= 'F':
		return value - 'A' + 10, true
	default:
		return 0, false
	}
}

// Keep imports used by helper functions in other document files.
var (
	_ = base64.StdEncoding
	_ = docxBulletGlyph
)
