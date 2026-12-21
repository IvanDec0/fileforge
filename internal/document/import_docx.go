// DOCX import for the canonical document model.
//
// The importer reads a Word package through the standalone docx library and
// walks its blocks in order. Runs keep bold, italic, underline, strike, colour,
// highlight/shading, code and hyperlinks; images are embedded as data URLs;
// tables keep their rows, cells, colspan, rowspan and nested tables; lists are
// rebuilt from real Word numbering definitions; footnotes are restored as
// footnote marks; and headers/footers text with page placeholders is mapped to
// the model's header/footer templates.
//
// What a re-import still cannot preserve because the canonical model has no
// equivalent:
//   - multiple sections: the first section supplies page setup and all body
//     blocks are flattened into one section (warned);
//   - first/even header and footer variants and rich header/footer content
//     (tables, images) are reduced or ignored with a warning;
//   - floating image positioning: an image always becomes an inline block;
//   - comments and tracked changes (revisions are accepted as final text);
//   - fields other than hyperlinks/page templates: their cached result text is
//     imported when present.
package document

import (
	"fmt"
	"math"
	"regexp"
	"strings"
	"unicode/utf8"

	docx "github.com/IvanDec0/go-docx/docx"
)

const (
	// docxTwipsTolerance accepts a page size that differs from a standard one
	// by less than a millimetre.
	docxTwipsTolerance = 100
	// docxEMUPerPixel converts Word's English Metric Units to CSS pixels at
	// the 96 dpi the model and exporters use.
	docxEMUPerPixel = 9525.0
	// docxMaxStyleWarnings caps the distinct unknown style names reported, so
	// a document that uses hundreds of custom styles cannot flood the UI.
	docxMaxStyleWarnings = 10
)

var (
	docxHyperlinkPattern = regexp.MustCompile(`HYPERLINK\s+"([^"]*)"`)
	docxDatePattern      = regexp.MustCompile(`\b\d{4}-\d{2}-\d{2}\b`)
)

// restoreHeaderFooterPlaceholders maps exported concrete title/date values
// back to the template placeholders the model uses, so re-exporting a document
// reproduces the original header/footer template.
func restoreHeaderFooterPlaceholders(text, title string) string {
	if title != "" {
		text = strings.ReplaceAll(text, title, "{title}")
	}
	return docxDatePattern.ReplaceAllString(text, "{date}")
}

// docxPageSizes lists the supported page sizes in twips, portrait orientation.
var docxPageSizes = []struct {
	name string
	size docx.PageSize
}{
	{name: "a4", size: docx.PageA4},
	{name: "letter", size: docx.PageLetter},
	{name: "legal", size: docx.PageLegal},
}

// ImportDOCX parses a Word package into the canonical document model. The
// returned warnings describe everything the import could not represent; they
// never abort the import.
func ImportDOCX(data []byte) (*Document, []string, error) {
	source, err := docx.Open(data)
	if err != nil {
		return nil, nil, fmt.Errorf("document: import docx: %w", err)
	}
	defer source.Close()
	numbering, numberingErr := readDOCXNumbering(source)
	if numberingErr != nil {
		// Reading numbering from the parsed model should not fail; if a
		// future model validation reports an error, keep the warning path.
	}
	importer := &docxImporter{
		styleWarnings: make(map[string]bool),
		numbering:     numbering,
		footnotes:     make(map[int]string),
		endnotes:      make(map[int]string),
	}
	if numberingErr != nil {
		importer.warn("The document numbering definitions could not be read; list items were imported as body paragraphs.")
	}
	for _, note := range source.Model().Footnotes {
		importer.footnotes[note.ID] = importBlocksText(note.Content)
	}
	for _, note := range source.Model().Endnotes {
		importer.endnotes[note.ID] = importBlocksText(note.Content)
	}
	if len(source.Model().Comments) > 0 {
		importer.warn("Comments are not preserved and were ignored.")
	}

	settings, err := importer.settings(source)
	if err != nil {
		return nil, importer.warnings, fmt.Errorf("document: import docx: %w", err)
	}

	content, err := importer.blocks(source)
	if err != nil {
		return nil, importer.warnings, fmt.Errorf("document: import docx: %w", err)
	}

	doc := &Document{
		Version:  CurrentVersion,
		Settings: settings,
		Content:  Node{Type: "doc", Content: content},
	}
	if err := doc.Validate(); err != nil {
		return nil, importer.warnings, fmt.Errorf("document: import docx: %w", err)
	}

	return doc, importer.warnings, nil
}

func importBlocksText(blocks []docx.Block) string {
	var parts []string
	for _, block := range blocks {
		if p, ok := block.(*docx.Paragraph); ok && p != nil {
			var text strings.Builder
			for _, inline := range p.Content {
				text.WriteString(importInlineText(inline))
			}
			if value := strings.TrimSpace(text.String()); value != "" {
				parts = append(parts, value)
			}
		}
	}
	return sanitizeDOCXText(strings.Join(parts, " "), maxFootnoteTextRunes)
}

func importInlineText(inline docx.Inline) string {
	switch item := inline.(type) {
	case *docx.Run:
		if item == nil || item.Deleted {
			return ""
		}
		var text strings.Builder
		for _, content := range item.Content {
			switch c := content.(type) {
			case docx.Text:
				text.WriteString(c.Value)
			case *docx.Text:
				if c != nil {
					text.WriteString(c.Value)
				}
			case docx.Tab:
				text.WriteByte(' ')
			case docx.Break:
				text.WriteByte(' ')
			}
		}
		return text.String()
	case *docx.Hyperlink:
		if item == nil {
			return ""
		}
		var text strings.Builder
		for _, child := range item.Content {
			text.WriteString(importInlineText(child))
		}
		return text.String()
	case *docx.Field:
		if item == nil {
			return ""
		}
		var text strings.Builder
		for _, child := range item.Result {
			text.WriteString(importInlineText(child))
		}
		if text.Len() > 0 {
			return text.String()
		}
		return ""
	default:
		return ""
	}
}

type docxImporter struct {
	warnings []string
	warned   map[string]bool

	// numbering maps a Word list instance and level to its number format, so a
	// paragraph that references numbering becomes a real model list instead of
	// a body paragraph. An empty map keeps the style-based fallback.
	numbering docxNumberingDefs

	footnotes map[int]string
	endnotes  map[int]string

	styleWarnings   map[string]bool
	styleWarningCap bool
}

func (i *docxImporter) warn(message string) {
	if i.warned == nil {
		i.warned = make(map[string]bool)
	}
	if i.warned[message] {
		return
	}
	i.warned[message] = true
	i.warnings = append(i.warnings, message)
}

// settings reads the first section, the document title and representable
// header/footer templates. A page size that does not match a supported one
// keeps the default and reports a warning.
func (i *docxImporter) settings(source *docx.Document) (Settings, error) {
	settings := Settings{}.Normalized()

	if title := sanitizeDOCXText(strings.TrimSpace(source.Metadata().Title), 500); title != "" {
		settings.Title = title
	}

	if source.SectionCount() == 0 {
		return settings, nil
	}
	section := source.Section(0)
	if section == nil {
		return settings, nil
	}

	orientation := "portrait"
	if section.Orientation == docx.Landscape {
		orientation = "landscape"
	}
	settings.Orientation = orientation

	if pageSize, ok := docxPageSizeName(section.PageSize); ok {
		settings.PageSize = pageSize
	} else {
		i.warn(fmt.Sprintf(
			"The DOCX page size (%d x %d twips) is not A4, Letter or Legal; A4 was used.",
			section.PageSize.Width, section.PageSize.Height))
		settings.PageSize = DefaultPageSize
	}

	settings.MarginsMM = Margins{
		Top:    docxTwipsToMM(int(section.Margins.Top)),
		Right:  docxTwipsToMM(int(section.Margins.Right)),
		Bottom: docxTwipsToMM(int(section.Margins.Bottom)),
		Left:   docxTwipsToMM(int(section.Margins.Left)),
	}
	settings.MarginsMM, _ = clampDOCXMargins(i, settings.MarginsMM)

	if text, ok := i.headerFooterTemplate(section.HeaderDefault); ok {
		settings.HeaderText = restoreHeaderFooterPlaceholders(text, settings.Title)
	} else {
		i.warn("The document header content could not be represented and was ignored.")
	}
	if text, ok := i.headerFooterTemplate(section.FooterDefault); ok {
		settings.FooterText = restoreHeaderFooterPlaceholders(text, settings.Title)
	} else {
		i.warn("The document footer content could not be represented and was ignored.")
	}
	for _, extra := range []*docx.HeaderFooter{
		section.HeaderFirst, section.HeaderEven, section.FooterFirst, section.FooterEven,
	} {
		if extra == nil || len(extra.Blocks) == 0 {
			continue
		}
		if text, ok := i.headerFooterTemplate(extra); !ok || strings.TrimSpace(text) != "" {
			i.warn("First-page and even-page headers or footers are not supported and were ignored.")
			break
		}
	}

	return settings, nil
}

// headerFooterTemplate converts a representable header/footer story into the
// model's template string. Only paragraphs made of text and recognized fields
// are representable; tables, images and other drawings report false.
func (i *docxImporter) headerFooterBlocks(blocks []docx.Block) ([]*docx.Paragraph, bool) {
	var paragraphs []*docx.Paragraph
	for _, block := range blocks {
		switch item := block.(type) {
		case *docx.Paragraph:
			if item == nil {
				return nil, false
			}
			paragraphs = append(paragraphs, item)
		case *docx.ContentControlBlock:
			if item == nil {
				return nil, false
			}
			nested, ok := i.headerFooterBlocks(item.Blocks)
			if !ok {
				return nil, false
			}
			paragraphs = append(paragraphs, nested...)
		default:
			return nil, false
		}
	}
	return paragraphs, true
}

func (i *docxImporter) headerFooterTemplate(hf *docx.HeaderFooter) (string, bool) {
	if hf == nil || len(hf.Blocks) == 0 {
		return "", true
	}
	paragraphs, ok := i.headerFooterBlocks(hf.Blocks)
	if !ok {
		return "", false
	}
	var texts []string
	for _, paragraph := range paragraphs {
		text, ok := i.headerFooterParagraphTemplate(paragraph)
		if !ok {
			return "", false
		}
		if strings.TrimSpace(text) != "" {
			texts = append(texts, text)
		}
	}
	return strings.Join(texts, " "), true
}

func (i *docxImporter) headerFooterParagraphTemplate(paragraph *docx.Paragraph) (string, bool) {
	var builder strings.Builder
	for _, inline := range paragraph.Content {
		if ok := i.appendHeaderFooterInline(&builder, inline); !ok {
			return "", false
		}
	}
	return builder.String(), true
}

func (i *docxImporter) appendHeaderFooterInline(builder *strings.Builder, inline docx.Inline) bool {
	switch item := inline.(type) {
	case *docx.Run:
		if item == nil || item.Deleted {
			return true
		}
		for _, content := range item.Content {
			switch c := content.(type) {
			case docx.Text:
				builder.WriteString(c.Value)
			case *docx.Text:
				if c != nil {
					builder.WriteString(c.Value)
				}
			case docx.Tab:
				builder.WriteByte(' ')
			case docx.Break:
				builder.WriteByte(' ')
			case docx.FootnoteReference, *docx.FootnoteReference, docx.EndnoteReference, *docx.EndnoteReference:
				// Header/footer notes are not representable; ignore them.
			case *docx.Image:
				return false
			default:
				return false
			}
		}
		return true
	case *docx.Field:
		if item == nil {
			return true
		}
		switch item.Type {
		case docx.FieldPage:
			builder.WriteString("{page}")
		case docx.FieldNumPages:
			builder.WriteString("{pages}")
		case docx.FieldDate:
			builder.WriteString("{date}")
		case docx.FieldTitle:
			builder.WriteString("{title}")
		case docx.FieldTOC:
			// A TOC in a header is not a supported template placeholder.
		case docx.FieldHyperlink:
			for _, result := range item.Result {
				if !i.appendHeaderFooterInline(builder, result) {
					return false
				}
			}
		default:
			// Use cached result text when available.
			for _, result := range item.Result {
				if !i.appendHeaderFooterInline(builder, result) {
					return false
				}
			}
		}
		return true
	case *docx.Hyperlink:
		if item == nil {
			return true
		}
		for _, child := range item.Content {
			if !i.appendHeaderFooterInline(builder, child) {
				return false
			}
		}
		return true
	case *docx.ContentControlInline:
		if item == nil {
			return true
		}
		for _, child := range item.Content {
			if !i.appendHeaderFooterInline(builder, child) {
				return false
			}
		}
		return true
	case *docx.RawInline:
		if item != nil && item.Text != "" {
			builder.WriteString(item.Text)
		}
		return true
	case *docx.BookmarkStart, *docx.BookmarkEnd, *docx.CommentRangeStart, *docx.CommentRangeEnd:
		return true
	default:
		return false
	}
}

// docxPageSizeName maps a Word page size to a model page size. Word reports the
// dimensions already rotated for a landscape section, so both orientations of
// every supported size are accepted.
func docxPageSizeName(size docx.PageSize) (string, bool) {
	for _, candidate := range docxPageSizes {
		width, height := int(candidate.size.Width), int(candidate.size.Height)
		if matchesDOCXTwips(int(size.Width), width) && matchesDOCXTwips(int(size.Height), height) {
			return candidate.name, true
		}
		if matchesDOCXTwips(int(size.Width), height) && matchesDOCXTwips(int(size.Height), width) {
			return candidate.name, true
		}
	}
	return "", false
}

func matchesDOCXTwips(value, want int) bool {
	return value > 0 && want > 0 && absInt(value-want) <= docxTwipsTolerance
}

func docxTwipsToMM(twips int) float64 {
	millimetres := docx.Twips(twips).ToMillimeters()
	return math.Round(millimetres*10) / 10
}

func clampDOCXMargins(i *docxImporter, margins Margins) (Margins, bool) {
	clamped := false
	values := []*float64{&margins.Top, &margins.Right, &margins.Bottom, &margins.Left}
	for _, value := range values {
		if math.IsNaN(*value) || math.IsInf(*value, 0) || *value < 0 {
			*value = 0
			clamped = true
			continue
		}
		if *value > MaxMarginMM {
			*value = MaxMarginMM
			clamped = true
		}
	}
	if clamped {
		i.warn(fmt.Sprintf("Page margins outside 0-%d mm were clamped.", int(MaxMarginMM)))
	}
	return margins, clamped
}

func (i *docxImporter) blocks(source *docx.Document) ([]Node, error) {
	var nodes []Node
	var lists docxListBuilder
	flushLists := func() {
		nodes = append(nodes, lists.flush()...)
	}
	sections := source.SectionCount()
	for sectionIndex := 0; sectionIndex < sections; sectionIndex++ {
		section := source.Section(sectionIndex)
		if section == nil {
			continue
		}
		for _, block := range section.Blocks {
			switch item := block.(type) {
			case *docx.Paragraph:
				if item == nil {
					continue
				}
				if i.appendNumberedParagraph(&lists, item) {
					continue
				}
				flushLists()
				nodes = append(nodes, i.paragraph(item)...)
			case *docx.Table:
				if item == nil {
					continue
				}
				flushLists()
				table, err := i.table(item)
				if err != nil {
					return nil, err
				}
				nodes = append(nodes, table...)
			case *docx.ContentControlBlock:
				if item == nil {
					continue
				}
				flushLists()
				for _, nested := range item.Blocks {
					switch inner := nested.(type) {
					case *docx.Paragraph:
						if inner != nil && !i.appendNumberedParagraph(&lists, inner) {
							nodes = append(nodes, i.paragraph(inner)...)
						}
					case *docx.Table:
						if inner != nil {
							table, err := i.table(inner)
							if err != nil {
								return nil, err
							}
							nodes = append(nodes, table...)
						}
					}
				}
			}
		}
	}
	flushLists()
	if sections > 1 {
		i.warn("Multiple sections were flattened into one.")
	}
	return nodes, nil
}

func (i *docxImporter) paragraph(paragraph *docx.Paragraph) []Node {
	styleID := paragraph.StyleID
	inlines, images, pageBreak := i.paragraphContent(paragraph)

	if len(inlines) == 0 && len(images) == 0 {
		if isDOCXHorizontalRule(paragraph) {
			return []Node{{Type: "horizontalRule"}}
		}
		if pageBreak {
			return []Node{{Type: "pageBreak"}}
		}
		return i.paragraphBlocks(paragraph, styleID, nil)
	}

	nodes := i.paragraphBlocks(paragraph, styleID, inlines)
	nodes = append(nodes, images...)
	if pageBreak {
		nodes = append(nodes, Node{Type: "pageBreak"})
	}
	return nodes
}

func isDOCXHorizontalRule(paragraph *docx.Paragraph) bool {
	borders := paragraph.Properties.Borders
	if borders == nil {
		return false
	}
	style := borders.Bottom.Style
	return style != "" && style != docx.BorderNone
}

func (i *docxImporter) paragraphContent(paragraph *docx.Paragraph) ([]Node, []Node, bool) {
	state := &docxInlineParseState{importer: i}
	for _, inline := range paragraph.Content {
		i.walkInline(inline, nil, state)
	}
	return state.inlines, state.images, state.pageBreak
}

type docxInlineParseState struct {
	importer  *docxImporter
	inlines   []Node
	images    []Node
	pageBreak bool
}

func (i *docxImporter) walkInline(inline docx.Inline, extraMarks []Mark, state *docxInlineParseState) {
	switch item := inline.(type) {
	case *docx.Run:
		if item == nil || item.Deleted {
			return
		}
		marks := append(append([]Mark(nil), extraMarks...), i.runMarks(item)...)
		for _, content := range item.Content {
			switch c := content.(type) {
			case docx.Text:
				i.appendImportedText(state, c.Value, marks)
			case *docx.Text:
				if c != nil {
					i.appendImportedText(state, c.Value, marks)
				}
			case docx.Tab:
				i.appendImportedText(state, "\t", marks)
			case *docx.Tab:
				i.appendImportedText(state, "\t", marks)
			case docx.Break:
				switch c.Type {
				case docx.BreakPage:
					state.pageBreak = true
				case docx.BreakColumn:
					i.warn("Column breaks were ignored.")
				default:
					state.inlines = append(state.inlines, Node{Type: "hardBreak"})
				}
			case *docx.Break:
				if c != nil {
					switch c.Type {
					case docx.BreakPage:
						state.pageBreak = true
					case docx.BreakColumn:
						i.warn("Column breaks were ignored.")
					default:
						state.inlines = append(state.inlines, Node{Type: "hardBreak"})
					}
				}
			case *docx.Image:
				if c == nil {
					continue
				}
				if node, ok := i.image(c); ok {
					state.images = append(state.images, node)
				}
			case docx.FootnoteReference:
				i.attachFootnote(state, item, c.ID)
			case *docx.FootnoteReference:
				if c != nil {
					i.attachFootnote(state, item, c.ID)
				}
			case docx.EndnoteReference:
				i.attachEndnote(state, c.ID)
			case *docx.EndnoteReference:
				if c != nil {
					i.attachEndnote(state, c.ID)
				}
			case docx.CommentReference, *docx.CommentReference:
				// Comments are warned once at document level.
			case docx.Symbol:
				if r, ok := parseSymbolRune(c.Char); ok {
					i.appendImportedText(state, string(r), marks)
				}
			case *docx.Symbol:
				if c != nil {
					if r, ok := parseSymbolRune(c.Char); ok {
						i.appendImportedText(state, string(r), marks)
					}
				}
			case docx.NoBreakHyphen:
				i.appendImportedText(state, "\u2011", marks)
			case *docx.NoBreakHyphen:
				i.appendImportedText(state, "\u2011", marks)
			case docx.SoftHyphen:
				i.appendImportedText(state, "\u00ad", marks)
			case *docx.SoftHyphen:
				i.appendImportedText(state, "\u00ad", marks)
			case *docx.RawRunContent:
				if c != nil && c.Text != "" {
					i.appendImportedText(state, c.Text, marks)
				}
			}
		}
	case *docx.Hyperlink:
		if item == nil {
			return
		}
		href := item.URL
		if href == "" && item.Anchor != "" {
			href = "#" + item.Anchor
		}
		marks := extraMarks
		if href != "" {
			marks = append(append([]Mark(nil), extraMarks...), Mark{Type: "link", Attrs: map[string]any{"href": href}})
		}
		for _, child := range item.Content {
			i.walkInline(child, marks, state)
		}
	case *docx.Field:
		if item == nil {
			return
		}
		if item.Type == docx.FieldTOC {
			return
		}
		marks := extraMarks
		if item.Type == docx.FieldHyperlink {
			if match := docxHyperlinkPattern.FindStringSubmatch(item.Instruction); len(match) == 2 && strings.TrimSpace(match[1]) != "" {
				marks = append(append([]Mark(nil), extraMarks...), Mark{
					Type: "link", Attrs: map[string]any{"href": strings.TrimSpace(match[1])},
				})
			}
		}
		for _, child := range item.Result {
			i.walkInline(child, marks, state)
		}
	case *docx.ContentControlInline:
		if item == nil {
			return
		}
		for _, child := range item.Content {
			i.walkInline(child, extraMarks, state)
		}
	case *docx.RawInline:
		if item != nil && item.Text != "" {
			i.appendImportedText(state, item.Text, extraMarks)
		}
	case *docx.BookmarkStart, *docx.BookmarkEnd, *docx.CommentRangeStart, *docx.CommentRangeEnd:
	}
}

func (i *docxImporter) appendImportedText(state *docxInlineParseState, value string, marks []Mark) {
	if value == "" {
		return
	}
	value = strings.ReplaceAll(value, "\r\n", "\n")
	value = strings.ReplaceAll(value, "\r", "\n")
	parts := strings.Split(value, "\n")
	for index, part := range parts {
		if index > 0 {
			state.inlines = append(state.inlines, Node{Type: "hardBreak"})
		}
		if part != "" {
			state.inlines = appendTextNode(state.inlines, part, marks)
		}
	}
}

func (i *docxImporter) attachFootnote(state *docxInlineParseState, run *docx.Run, id int) {
	text := i.footnotes[id]
	if text == "" {
		text = i.endnotes[id]
	}
	if text == "" {
		return
	}
	mark := Mark{Type: "footnote", Attrs: map[string]any{"text": text}}
	for index := len(state.inlines) - 1; index >= 0; index-- {
		node := &state.inlines[index]
		if node.Type != "text" {
			continue
		}
		if containsMark(node.Marks, "footnote") {
			continue
		}
		node.Marks = append(node.Marks, mark)
		return
	}
	state.inlines = append(state.inlines, Node{Type: "text", Text: " ", Marks: []Mark{mark}})
}

func (i *docxImporter) attachEndnote(state *docxInlineParseState, id int) {
	text := i.endnotes[id]
	if text == "" {
		text = i.footnotes[id]
	}
	if text == "" {
		return
	}
	mark := Mark{Type: "footnote", Attrs: map[string]any{"text": text}}
	for index := len(state.inlines) - 1; index >= 0; index-- {
		node := &state.inlines[index]
		if node.Type != "text" || containsMark(node.Marks, "footnote") {
			continue
		}
		node.Marks = append(node.Marks, mark)
		return
	}
	state.inlines = append(state.inlines, Node{Type: "text", Text: " ", Marks: []Mark{mark}})
}

func parseSymbolRune(value string) (rune, bool) {
	value = strings.TrimSpace(value)
	if value == "" {
		return 0, false
	}
	var n int64
	if _, err := fmt.Sscanf(value, "%x", &n); err != nil || n <= 0 {
		return 0, false
	}
	if n > utf8.MaxRune {
		return 0, false
	}
	return rune(n), true
}

func (i *docxImporter) paragraphBlocks(paragraph *docx.Paragraph, styleID string, inlines []Node) []Node {
	normalized := normalizeDOCXStyle(styleID)

	switch {
	case normalized == "" || normalized == "normal":
		return []Node{i.newParagraph(paragraph, "", inlines)}

	case strings.HasPrefix(normalized, "heading"):
		level, err := parseStyleLevel(strings.TrimPrefix(normalized, "heading"))
		if err != nil || level < 1 {
			return i.unsupportedStyle(paragraph, styleID, inlines)
		}
		if level > MaxHeadingLevel {
			i.warn(fmt.Sprintf("Heading level %d was clamped to %d.", level, MaxHeadingLevel))
			level = MaxHeadingLevel
		}
		return []Node{i.newHeading(paragraph, level, inlines)}

	case normalized == "title":
		i.warn("The Title style was imported as a level 1 heading.")
		return []Node{i.newHeading(paragraph, 1, inlines)}

	case normalized == "subtitle":
		return []Node{i.newParagraph(paragraph, "lead", inlines)}

	case normalized == "caption":
		return []Node{i.newParagraph(paragraph, "caption", inlines)}

	case normalized == "quote" || normalized == "intensequote":
		return []Node{{
			Type:    "blockquote",
			Content: []Node{i.newParagraph(paragraph, "", inlines)},
		}}

	case normalized == "listbullet" || normalized == "listnumber" ||
		normalized == "listparagraph" || normalized == "listcontinue":
		if isTaskGlyphParagraph(inlines) {
			return []Node{i.newParagraph(paragraph, "", inlines)}
		}
		i.warn("Lists and numbering are not preserved; list items were imported as body paragraphs.")
		return []Node{i.newParagraph(paragraph, "", inlines)}
	}

	return i.unsupportedStyle(paragraph, styleID, inlines)
}

func isTaskGlyphParagraph(inlines []Node) bool {
	for _, node := range inlines {
		if node.Type == "hardBreak" {
			continue
		}
		if node.Type != "text" {
			return false
		}
		text := strings.TrimSpace(node.Text)
		return strings.HasPrefix(text, "☐") || strings.HasPrefix(text, "☒")
	}
	return false
}

func parseStyleLevel(suffix string) (int, error) {
	level := 0
	if suffix == "" {
		return 0, fmt.Errorf("missing level")
	}
	for _, r := range suffix {
		if r < '0' || r > '9' {
			return 0, fmt.Errorf("not numeric")
		}
		level = level*10 + int(r-'0')
	}
	return level, nil
}

func (i *docxImporter) unsupportedStyle(paragraph *docx.Paragraph, styleID string, inlines []Node) []Node {
	if styleID != "" && !i.styleWarnings[styleID] {
		if len(i.styleWarnings) >= docxMaxStyleWarnings {
			if !i.styleWarningCap {
				i.styleWarningCap = true
				i.warn(fmt.Sprintf("More than %d unsupported styles were imported as body paragraphs.", docxMaxStyleWarnings))
			}
		} else {
			i.styleWarnings[styleID] = true
			i.warn(fmt.Sprintf("The style %q is not supported and was imported as a body paragraph.", styleID))
		}
	}
	return []Node{i.newParagraph(paragraph, "", inlines)}
}

func (i *docxImporter) newParagraph(paragraph *docx.Paragraph, style string, inlines []Node) Node {
	attrs := map[string]any{}
	if style != "" {
		attrs["style"] = style
	}
	if alignment := docxAlignment(paragraph.Properties.Alignment); alignment != "" {
		attrs["textAlign"] = alignment
	}
	node := Node{Type: "paragraph", Content: inlines}
	if len(attrs) > 0 {
		node.Attrs = attrs
	}
	return node
}

func (i *docxImporter) newHeading(paragraph *docx.Paragraph, level int, inlines []Node) Node {
	node := Node{
		Type:    "heading",
		Attrs:   map[string]any{"level": level},
		Content: inlines,
	}
	if alignment := docxAlignment(paragraph.Properties.Alignment); alignment != "" {
		node.Attrs["textAlign"] = alignment
	}
	return node
}

func docxAlignment(alignment docx.Alignment) string {
	switch alignment {
	case docx.AlignCenter:
		return "center"
	case docx.AlignRight:
		return "right"
	case docx.AlignJustify:
		return "justify"
	default:
		return ""
	}
}

// normalizeDOCXStyle lowercases a style ID and removes spaces, so "Heading 1",
// "heading1" and "Heading1" all map to the same built-in style.
func normalizeDOCXStyle(styleID string) string {
	normalized := strings.ToLower(strings.TrimSpace(styleID))
	normalized = strings.ReplaceAll(normalized, " ", "")
	normalized = strings.ReplaceAll(normalized, "_", "")
	return normalized
}

func (i *docxImporter) runMarks(run *docx.Run) []Mark {
	var marks []Mark
	props := run.Properties

	if props.Bold {
		marks = append(marks, Mark{Type: "bold"})
	}
	if props.Italic {
		marks = append(marks, Mark{Type: "italic"})
	}
	if props.Strike {
		marks = append(marks, Mark{Type: "strike"})
	}
	if props.Underline != nil && props.Underline.Present &&
		props.Underline.Style != "" && props.Underline.Style != docx.UnderlineNone {
		marks = append(marks, Mark{Type: "underline"})
	}

	font := strings.TrimSpace(props.Fonts.ASCII)
	if font == "" {
		font = strings.TrimSpace(props.Fonts.HighAnsi)
	}
	code := strings.Contains(strings.ToLower(font), "mono")
	shading := props.Shading
	if shading == nil {
		if props.Highlight != "" && props.Highlight != docx.HighlightNone {
			fill := highlightHex(props.Highlight)
			marks = append(marks, shadingMark(fill))
		}
	} else {
		fill := ""
		if shading.Fill.Set || shading.Fill.Color != (docx.Color{}) {
			fill = shading.Fill.Color.HexString()
		}
		if code && strings.EqualFold(fill, "F2F2F2") {
			// code mark represented by the exporter as mono font + light grey shading
		} else if fill != "" {
			marks = append(marks, Mark{Type: "highlight", Attrs: map[string]any{"color": "#" + strings.ToLower(fill)}})
		} else if shading.Pattern == docx.ShadingSolid && shading.Color.Set {
			marks = append(marks, Mark{Type: "highlight", Attrs: map[string]any{"color": "#" + strings.ToLower(shading.Color.Color.HexString())}})
		}
	}
	if code {
		marks = append(marks, Mark{Type: "code"})
	}
	if props.Color.Set || props.Color.Color != (docx.Color{}) {
		if !props.Color.Color.Auto {
			marks = append(marks, Mark{
				Type:  "textStyle",
				Attrs: map[string]any{"color": "#" + strings.ToLower(props.Color.Color.HexString())},
			})
		}
	}
	return marks
}

func shadingMark(hex string) Mark {
	hex = strings.ToLower(strings.TrimPrefix(hex, "#"))
	return Mark{Type: "highlight", Attrs: map[string]any{"color": "#" + hex}}
}

func highlightHex(highlight docx.Highlight) string {
	// Word's fixed legacy highlight palette.
	switch highlight {
	case docx.HighlightBlack:
		return "000000"
	case docx.HighlightBlue:
		return "0000ff"
	case docx.HighlightCyan:
		return "00ffff"
	case docx.HighlightGreen:
		return "008000"
	case docx.HighlightMagenta:
		return "ff00ff"
	case docx.HighlightRed:
		return "ff0000"
	case docx.HighlightYellow:
		return "ffff00"
	case docx.HighlightWhite:
		return "ffffff"
	case docx.HighlightDarkBlue:
		return "000080"
	case docx.HighlightDarkCyan:
		return "008080"
	case docx.HighlightDarkGreen:
		return "008000"
	case docx.HighlightDarkMagenta:
		return "800080"
	case docx.HighlightDarkRed:
		return "800000"
	case docx.HighlightDarkYellow:
		return "808000"
	case docx.HighlightDarkGray:
		return "808080"
	case docx.HighlightLightGray:
		return "d3d3d3"
	default:
		return "ffff00"
	}
}

func (i *docxImporter) image(image *docx.Image) (Node, bool) {
	if image == nil || len(image.Data) == 0 {
		return Node{}, false
	}
	src, ok := imageDataURL(image.Data)
	if !ok {
		i.warn("An embedded image was not a supported PNG, JPEG, GIF or WebP image and was dropped.")
		return Node{}, false
	}
	attrs := map[string]any{"src": src}
	if alt := strings.TrimSpace(image.AltText); alt != "" {
		attrs["alt"] = alt
	}
	if width := docxImageWidth(image); width > 0 {
		attrs["width"] = width
	}
	return Node{Type: "image", Attrs: attrs}, true
}

func docxImageWidth(image *docx.Image) int {
	if image.Width > 0 {
		return int(math.Round(float64(image.Width) / docxEMUPerPixel))
	}
	return image.PixelWidth
}

// table reads rows, cells and merges. The library exposes physical Word cells:
// horizontal merges carry gridSpan; vertical merges have a restart cell followed
// by continuation cells. The canonical model rebuilds colspan/rowspan from
// those, and a continuation that cannot be linked back is a warning.
func (i *docxImporter) table(table *docx.Table) ([]Node, error) {
	if table == nil {
		return nil, nil
	}
	var rows []Node
	origins := make(map[int]*docxMergeOrigin)

	for rowIndex, row := range table.Rows {
		cellType := "tableCell"
		if rowIndex == 0 || row.Properties.Header {
			cellType = "tableHeader"
		}
		var cells []Node
		column := 0
		for _, cell := range row.Cells {
			span := cell.Properties.GridSpan
			if span < MinSpan {
				span = MinSpan
			}
			if span > MaxSpan {
				i.warn(fmt.Sprintf("A table cell spanning %d columns was reduced to %d.", span, MaxSpan))
				span = MaxSpan
			}

			if cell.Properties.VerticalMerge == docx.VMergeContinue {
				origin := origins[column]
				if origin != nil && origin.span == span {
					origin.rows++
					column += span
					continue
				}
				i.warn("A vertically merged table cell could not be reconstructed and was imported as a plain cell.")
			}

			content, err := i.cellBlocks(&cell)
			if err != nil {
				return nil, err
			}
			attrs := map[string]any{}
			if span > 1 {
				attrs["colspan"] = span
			}
			if cell.Properties.VerticalMerge == docx.VMergeRestart {
				origins[column] = &docxMergeOrigin{attrs: attrs, span: span, rows: 1}
			}
			cells = append(cells, Node{Type: cellType, Attrs: attrs, Content: content})
			column += span
		}
		if len(cells) > 0 {
			rows = append(rows, Node{Type: "tableRow", Content: cells})
		}
	}

	for _, origin := range origins {
		if origin.rows > 1 {
			origin.attrs["rowspan"] = origin.rows
		}
	}
	if len(rows) == 0 {
		return nil, nil
	}
	return []Node{{Type: "table", Content: rows}}, nil
}

type docxMergeOrigin struct {
	attrs map[string]any
	span  int
	rows  int
}

func (i *docxImporter) cellBlocks(cell *docx.TableCell) ([]Node, error) {
	var content []Node
	for _, block := range cell.Blocks {
		switch item := block.(type) {
		case *docx.Paragraph:
			if item != nil {
				content = append(content, i.paragraph(item)...)
			}
		case *docx.Table:
			nested, err := i.table(item)
			if err != nil {
				return nil, err
			}
			content = append(content, nested...)
		case *docx.ContentControlBlock:
			if item != nil {
				for _, nested := range item.Blocks {
					switch inner := nested.(type) {
					case *docx.Paragraph:
						if inner != nil {
							content = append(content, i.paragraph(inner)...)
						}
					case *docx.Table:
						if inner != nil {
							table, err := i.table(inner)
							if err != nil {
								return nil, err
							}
							content = append(content, table...)
						}
					}
				}
			}
		}
	}
	return content, nil
}

func sanitizeDOCXText(text string, limit int) string {
	var builder strings.Builder
	for _, r := range text {
		if r < 0x20 || r == 0x7f {
			builder.WriteByte(' ')
			continue
		}
		builder.WriteRune(r)
	}
	clean := strings.TrimSpace(strings.Join(strings.Fields(builder.String()), " "))
	if utf8.RuneCountInString(clean) > limit {
		clean = string([]rune(clean)[:limit])
	}
	return clean
}

func absInt(value int) int {
	if value < 0 {
		return -value
	}
	return value
}
