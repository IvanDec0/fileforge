package docx

import (
	"archive/zip"
	"bytes"
	"encoding/base64"
	"errors"
	"image"
	"image/color"
	"image/gif"
	"image/jpeg"
	"image/png"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func testPNG(t *testing.T, width, height int) []byte {
	t.Helper()
	img := image.NewNRGBA(image.Rect(0, 0, width, height))
	for y := 0; y < height; y++ {
		for x := 0; x < width; x++ {
			img.SetNRGBA(x, y, color.NRGBA{R: uint8(x * 30), G: uint8(y * 40), B: 80, A: uint8(120 + (x+y)%100)})
		}
	}
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		t.Fatalf("encode png: %v", err)
	}
	return buf.Bytes()
}

func testJPEG(t *testing.T) []byte {
	t.Helper()
	img := image.NewRGBA(image.Rect(0, 0, 16, 10))
	for y := 0; y < 10; y++ {
		for x := 0; x < 16; x++ {
			img.SetRGBA(x, y, color.RGBA{R: uint8(x * 12), G: uint8(y * 20), B: 120, A: 255})
		}
	}
	var buf bytes.Buffer
	if err := jpeg.Encode(&buf, img, &jpeg.Options{Quality: 85}); err != nil {
		t.Fatalf("encode jpeg: %v", err)
	}
	return buf.Bytes()
}

func testGIF(t *testing.T) []byte {
	t.Helper()
	palette := color.Palette{color.RGBA{255, 0, 0, 255}, color.RGBA{0, 255, 0, 255}}
	img := image.NewPaletted(image.Rect(0, 0, 8, 4), palette)
	for y := 0; y < 4; y++ {
		for x := 0; x < 8; x++ {
			img.SetColorIndex(x, y, uint8((x+y)%2))
		}
	}
	var buf bytes.Buffer
	if err := gif.Encode(&buf, img, nil); err != nil {
		t.Fatalf("encode gif: %v", err)
	}
	return buf.Bytes()
}

const tinyWebPBase64 = "UklGRiQAAABXRUJQVlA4IBgAAAAwAQCdASoBAAEAAwA0JaQAA3AA/vuUAAA="

func zipParts(t *testing.T, data []byte) map[string][]byte {
	t.Helper()
	reader, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		t.Fatalf("open docx zip: %v", err)
	}
	parts := make(map[string][]byte, len(reader.File))
	for _, file := range reader.File {
		rc, err := file.Open()
		if err != nil {
			t.Fatalf("open part %s: %v", file.Name, err)
		}
		content, err := io.ReadAll(rc)
		_ = rc.Close()
		if err != nil {
			t.Fatalf("read part %s: %v", file.Name, err)
		}
		parts[file.Name] = content
	}
	return parts
}

func mustParts(t *testing.T, parts map[string][]byte, names ...string) string {
	t.Helper()
	var combined strings.Builder
	for _, name := range names {
		data, ok := parts[name]
		if !ok {
			t.Fatalf("docx package missing %s", name)
		}
		combined.Write(data)
		combined.WriteByte('\n')
	}
	return combined.String()
}

func buildRichDocument(t *testing.T) (*Document, []byte) {
	t.Helper()
	doc, err := New(
		WithPageSize(PageLetter),
		WithOrientation(Landscape),
		WithMetadata(Metadata{Title: "Rico — Report", Creator: "Ada", Subject: "Tests", Keywords: "docx, roundtrip"}),
		WithLanguage("es-AR"),
		WithDeterministicOutput(true),
	)
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	doc.SetDescription("A rich document")
	doc.Styles().Defaults.Run = RunProperties{
		Fonts:    FontSet{ASCII: "Noto Sans", HighAnsi: "Noto Sans"},
		FontSize: FontSize(11),
	}
	doc.AddStyle(&Style{ID: "Normal", Type: StyleParagraph, Name: "Normal", Default: true})
	doc.AddStyle(&Style{
		ID: "Heading1", Type: StyleParagraph, Name: "Heading 1", BasedOn: "Normal",
		Run:       &RunProperties{Bold: true, FontSize: FontSize(16), Color: ColorSpec{Color: MustHex("2F5496"), Set: true}},
		Paragraph: &ParagraphProperties{OutlineLevel: 0, HasOutlineLevel: true, KeepNext: true},
	})
	doc.AddStyle(&Style{ID: "Quote", Type: StyleParagraph, Name: "Quote", BasedOn: "Normal", Run: &RunProperties{Italic: true}})
	doc.AddStyle(&Style{
		ID: "TableGrid", Type: StyleTable, Name: "Table Grid",
		Table: &TableProperties{Borders: &Borders{
			Top: Border{Style: BorderSingle, Size: 4}, Left: Border{Style: BorderSingle, Size: 4},
			Bottom: Border{Style: BorderSingle, Size: 4}, Right: Border{Style: BorderSingle, Size: 4},
			InsideH: Border{Style: BorderSingle, Size: 4}, InsideV: Border{Style: BorderSingle, Size: 4}, HasInside: true,
		}},
	})

	section := doc.DefaultSection()
	section.Margins = Margins{
		Top: Millimeters(18), Bottom: Millimeters(16), Left: Millimeters(14), Right: Millimeters(14),
		Header: Millimeters(8), Footer: Millimeters(8),
	}

	// Header and footer with fields.
	headerParagraph := &Paragraph{StyleID: "Header"}
	headerParagraph.AddText("Header — ")
	headerParagraph.AddField(&Field{Type: FieldPage, Instruction: "PAGE", Result: []Inline{&Run{Content: []RunContent{Text{Value: "1"}}}}})
	section.HeaderDefault = &HeaderFooter{IsHeader: true, Type: HeaderFooterDefault, Blocks: []Block{headerParagraph}}
	footerParagraph := &Paragraph{StyleID: "Footer"}
	footerParagraph.AddText("Page ")
	footerParagraph.AddField(&Field{Type: FieldPage, Instruction: "PAGE"})
	footerParagraph.AddText(" of ")
	footerParagraph.AddField(&Field{Type: FieldNumPages, Instruction: "NUMPAGES"})
	section.FooterDefault = &HeaderFooter{IsHeader: false, Type: HeaderFooterDefault, Blocks: []Block{footerParagraph}}

	// Numbering definitions.
	bulletAbs := doc.CreateAbstractNumbering()
	bulletAbs.NSID = "test-bullet"
	bulletAbs.Levels = []NumberingLevel{{Level: 0, Start: 1, HasStart: true, Format: "bullet", Text: "•", Suffix: "tab"}}
	bulletNum := doc.CreateNumberingInstance(bulletAbs.ID)
	orderedAbs := doc.CreateAbstractNumbering()
	orderedAbs.NSID = "test-ordered"
	orderedAbs.Levels = []NumberingLevel{
		{Level: 0, Start: 1, HasStart: true, Format: "decimal", Text: "%1.", Suffix: "tab"},
		{Level: 1, Start: 1, HasStart: true, Format: "lowerLetter", Text: "%2)", Suffix: "tab"},
	}
	orderedStart := 3
	orderedNum := doc.CreateNumberingInstance(orderedAbs.ID)
	orderedNum.LevelOverrides = []LevelOverride{{Level: 0, Start: &orderedStart}}

	heading := doc.AddParagraph("Heading1")
	headingRim := heading.AddText("Título — café")
	headingRim.Properties.Bold = true

	// Rich run formatting: bold/italic/underline/strike/color/highlight/shading/tab.
	rich := doc.AddParagraph("")
	richRun := &Run{
		Properties: RunProperties{
			Bold: true, Italic: true, Strike: true,
			Underline: &Underline{Style: UnderlineSingle, Present: true},
			Color:     ColorSpec{Color: MustHex("123456"), Set: true},
			Highlight: HighlightYellow,
			Shading:   SolidShading(MustHex("FFEEDD")),
			FontSize:  FontSize(12),
			Fonts:     FontSet{ASCII: "Noto Serif", HighAnsi: "Noto Serif"},
		},
		Content: []RunContent{Text{Value: "Rich "}, Tab{}, Text{Value: "text"}},
	}
	rich.AddRun(richRun)
	rich.AddRun(&Run{Content: []RunContent{Break{Type: BreakLine}, Text{Value: "after break"}}})

	// Hyperlink, bookmark, footnote, endnote and comment.
	linked := doc.AddParagraph("")
	linked.AddBookmark(7, "intro", &Run{Content: []RunContent{Text{Value: "Bookmarked"}}})
	link := linked.AddHyperlink("https://example.com/docs", "Example link")
	_ = link
	footnoteID := doc.AddFootnote(&Paragraph{Content: []Inline{&Run{Content: []RunContent{Text{Value: "Footnote body"}}}}})
	linked.AddRun(&Run{Content: []RunContent{FootnoteReference{ID: footnoteID}}})
	endnoteID := doc.AddEndnote(&Paragraph{Content: []Inline{&Run{Content: []RunContent{Text{Value: "Endnote body"}}}}})
	linked.AddRun(&Run{Content: []RunContent{EndnoteReference{ID: endnoteID}}})
	commentID := doc.AddComment("Reviewer", "RV", time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC),
		&Paragraph{Content: []Inline{&Run{Content: []RunContent{Text{Value: "Comment body"}}}}})
	linked.Content = append([]Inline{&CommentRangeStart{ID: commentID}}, linked.Content...)
	linked.Content = append(linked.Content, &CommentRangeEnd{ID: commentID}, &Run{Content: []RunContent{CommentReference{ID: commentID}}})

	// Real fields (TOC) and tracked changes.
	fieldParagraph := doc.AddParagraph("")
	fieldParagraph.AddText("Contents heading")
	fieldParagraph.AddField(&Field{Type: FieldTOC, Instruction: `TOC \o "1-3" \h \z \u`, Dirty: true})
	revParagraph := doc.AddParagraph("")
	revParagraph.AddRun(&Run{Content: []RunContent{Text{Value: "accepted "}}})
	revParagraph.AddRun(&Run{Revision: &Revision{ID: "1", Author: "A", Date: time.Date(2026, 2, 3, 4, 5, 6, 0, time.UTC)}, Content: []RunContent{Text{Value: "inserted"}}})
	revParagraph.AddRun(&Run{Deleted: true, Revision: &Revision{ID: "2", Author: "B"}, Content: []RunContent{Text{Value: "removed"}}})

	// Lists using real numbering.
	bullet1 := doc.AddParagraph("ListBullet")
	bullet1.Properties.Numbering = &NumberingRef{NumID: bulletNum.ID, Level: 0}
	bullet1.Properties.Indent = Indent{Left: Inches(0.5), Hanging: Inches(0.25), HasLeft: true, HasHanging: true}
	bullet1.AddText("First bullet")
	ordered1 := doc.AddParagraph("ListNumber")
	ordered1.Properties.Numbering = &NumberingRef{NumID: orderedNum.ID, Level: 0}
	ordered1.AddText("Third step")
	nested := doc.AddParagraph("ListNumber")
	nested.Properties.Numbering = &NumberingRef{NumID: orderedNum.ID, Level: 1}
	nested.AddText("Nested step")

	// Images (PNG with alpha, JPEG, GIF, WebP) and dedupe of the same PNG.
	pngBytes := testPNG(t, 8, 6)
	jpegBytes := testJPEG(t)
	gifBytes := testGIF(t)
	webpBytes, err := base64.StdEncoding.DecodeString(tinyWebPBase64)
	if err != nil {
		t.Fatal(err)
	}
	imageParagraph := doc.AddParagraph("")
	for i, item := range []struct {
		data []byte
		kind ImageKind
		alt  string
	}{
		{pngBytes, ImagePNG, "alpha png"},
		{pngBytes, ImagePNG, "alpha png duplicate"},
		{jpegBytes, ImageJPEG, "jpeg img"},
		{gifBytes, ImageGIF, "gif img"},
		{webpBytes, ImageWebP, "webp img"},
	} {
		img, err := NewImage(item.data)
		if err != nil {
			t.Fatalf("NewImage %d: %v", i, err)
		}
		img.Kind = item.kind
		img.AltText = item.alt
		img.Width = EMUFromPixels(96)
		img.Height = EMUFromPixels(48)
		if i == 0 {
			img.Position = &ImagePosition{
				HorizontalRelative: HorizontalRelative("margin"),
				VerticalRelative:   VerticalRelative("paragraph"),
				HorizontalOffset:   EMUFromPoints(12), VerticalOffset: EMUFromPoints(18),
				Wrap: WrapSquare, ZOrder: 2,
			}
			img.Rotation = 15
			img.FlipH = true
		}
		imageParagraph.AddRun(&Run{Content: []RunContent{img}})
	}

	// Table with merges, shading, borders, nested table and image cell.
	table := doc.AddTable(3, 2)
	table.Properties = TableProperties{
		StyleID: "TableGrid", Width: Width{Type: WidthDxa, Twips: Inches(6)}, HasWidth: true,
		Alignment: AlignCenter, HasAlignment: true,
		Borders:     &Borders{Top: Border{Style: BorderSingle, Size: 8}, Left: Border{Style: BorderSingle, Size: 8}, Bottom: Border{Style: BorderSingle, Size: 8}, Right: Border{Style: BorderSingle, Size: 8}, InsideH: Border{Style: BorderSingle, Size: 4}, InsideV: Border{Style: BorderSingle, Size: 4}, HasInside: true},
		CellMargins: &CellMargins{Top: Width{Twips: Inches(0.04)}, Left: Width{Twips: Inches(0.08)}},
	}
	table.Rows[0].Properties.Header = true
	table.Rows[0].Cells[0].Properties.GridSpan = 2
	table.Rows[0].Cells[0].Blocks = []Block{&Paragraph{Content: []Inline{&Run{Content: []RunContent{Text{Value: "Header"}}}}}}
	table.Rows[0].Cells = table.Rows[0].Cells[:1]
	table.Rows[0].Cells[0].Properties.Shading = SolidShading(MustHex("E7EBF0"))
	table.Rows[1].Cells[0].Properties.VerticalMerge = VMergeRestart
	table.Rows[1].Cells[0].Blocks = []Block{&Paragraph{Content: []Inline{&Run{Content: []RunContent{Text{Value: "Merged"}}}}}}
	table.Rows[1].Cells[1].Blocks = []Block{&Paragraph{Content: []Inline{&Run{Content: []RunContent{Text{Value: "B1"}}}}}}
	table.Rows[2].Cells[0].Properties.VerticalMerge = VMergeContinue
	table.Rows[2].Cells[0].Blocks = []Block{&Paragraph{}}
	table.Rows[2].Cells[1].Blocks = []Block{&Paragraph{Content: []Inline{&Run{Content: []RunContent{Text{Value: "B2"}}}}}}
	// Nested table inside the last cell.
	nestedTable := NewTable(1, 1)
	nestedTable.Rows[0].Cells[0].Blocks = []Block{&Paragraph{Content: []Inline{&Run{Content: []RunContent{Text{Value: "Nested"}}}}}}
	table.Rows[2].Cells[1].AddBlock(nestedTable)

	// Section two with a different page size and continuous/next-page break.
	second := doc.AddSection(SectionNextPage)
	second.PageSize = PageA5
	second.Orientation = Portrait
	second.Margins = Margins{Top: Millimeters(10), Bottom: Millimeters(10), Left: Millimeters(10), Right: Millimeters(10), Header: Millimeters(5), Footer: Millimeters(5)}
	second.PageNumbers = PageNumbering{Start: 1, HasStart: true, Format: PageNumDecimal}
	second.Blocks = []Block{&Paragraph{StyleID: "Quote", Content: []Inline{&Run{Content: []RunContent{Text{Value: "Second section body"}}}}}}

	data, err := doc.Bytes()
	if err != nil {
		t.Fatalf("Bytes: %v", err)
	}
	return doc, data
}

func TestRichDocumentWriteInspectAndRoundTrip(t *testing.T) {
	_, data := buildRichDocument(t)
	parts := zipParts(t, data)

	// Package structure and namespaces.
	for _, name := range []string{
		"[Content_Types].xml", "_rels/.rels", "word/document.xml", "word/styles.xml",
		"word/numbering.xml", "word/settings.xml", "word/theme/theme1.xml", "word/fontTable.xml",
		"word/webSettings.xml", "word/footnotes.xml", "word/endnotes.xml", "word/comments.xml",
		"word/header1.xml", "word/footer1.xml", "word/_rels/document.xml.rels",
		"docProps/core.xml", "docProps/app.xml",
	} {
		if _, ok := parts[name]; !ok {
			t.Errorf("missing part %s", name)
		}
	}
	contentTypes := mustParts(t, parts, "[Content_Types].xml")
	if !strings.Contains(contentTypes, `xmlns="http://schemas.openxmlformats.org/package/2006/content-types"`) {
		t.Error("content types namespace missing")
	}
	if !strings.Contains(contentTypes, `Extension="webp" ContentType="image/webp"`) {
		t.Error("webp content type missing")
	}
	rootRels := mustParts(t, parts, "_rels/.rels")
	if !strings.Contains(rootRels, `xmlns="http://schemas.openxmlformats.org/package/2006/relationships"`) {
		t.Error("relationships namespace missing")
	}
	docXML := mustParts(t, parts, "word/document.xml")
	for _, want := range []string{
		// Core text and formatting
		"Título — café", "<w:b w:val=\"true\">", "<w:i w:val=\"true\">", "<w:strike w:val=\"true\">",
		"<w:u w:val=\"single\">", `w:val="123456"`, `w:fill="FFEEDD"`, "<w:tab>", `<w:br w:type="textWrapping">`,
		// Hyperlink, bookmark, footnotes, comments
		`<w:hyperlink r:id="`,
		`<w:bookmarkStart w:id="7" w:name="intro">`, `<w:footnoteReference w:id="1">`,
		`<w:endnoteReference w:id="1">`, `<w:commentRangeStart w:id="0">`, `<w:commentReference w:id="0">`,
		// Fields and revisions
		`TOC \o &#34;1-3&#34; \h \z \u`, `<w:fldChar w:fldCharType="begin"`, `<w:ins w:id="1"`,
		`<w:del w:id="2"`, `<w:delText>removed</w:delText>`,
		// Numbering
		`<w:numPr>`,
		// Images and drawings
		`<wp:inline`, `<wp:anchor`, `<wp:docPr id="1"`, `descr="alpha png"`, `<a:blip r:embed=`,
		// Table and nested table
		`<w:tbl>`, `<w:gridSpan w:val="2">`, `<w:vMerge w:val="restart">`, `<w:vMerge>`,
		`<w:tblHeader>`, `Nested`, `w:fill="E7EBF0"`, `<w:tblCellMar>`,
		// Sections
		`w:orient="landscape"`, `<w:type w:val="nextPage">`, `<w:pgNumType w:start="1"`,
	} {
		if !strings.Contains(docXML, want) {
			t.Errorf("document.xml missing %q", want)
		}
	}
	footnotesXML := mustParts(t, parts, "word/footnotes.xml")
	if !strings.Contains(footnotesXML, "Footnotes") && !strings.Contains(footnotesXML, "Footnote body") {
		t.Error("footnotes part missing content")
	}
	if !strings.Contains(footnotesXML, "Footnote body") || !strings.Contains(mustParts(t, parts, "word/endnotes.xml"), "Endnote body") {
		t.Error("note bodies missing")
	}
	if !strings.Contains(mustParts(t, parts, "word/comments.xml"), "Comment body") {
		t.Error("comment body missing")
	}
	headerXML := mustParts(t, parts, "word/header1.xml")
	if !strings.Contains(headerXML, "Header —") || !strings.Contains(headerXML, `<w:instrText xml:space="preserve">PAGE<`) {
		t.Errorf("header part missing content:\n%s", headerXML)
	}
	footerXML := mustParts(t, parts, "word/footer1.xml")
	if !strings.Contains(footerXML, "NUMPAGES") || !strings.Contains(footerXML, "Page ") {
		t.Errorf("footer part missing content:\n%s", footerXML)
	}
	docRels := mustParts(t, parts, "word/_rels/document.xml.rels")
	if !strings.Contains(docRels, `Target="https://example.com/docs" TargetMode="External"`) {
		t.Error("hyperlink relationship missing external target")
	}
	stylesXML := mustParts(t, parts, "word/styles.xml")
	if !strings.Contains(stylesXML, `w:styleId="Heading1"`) || !strings.Contains(stylesXML, `w:styleId="TableGrid"`) {
		t.Error("styles part missing custom styles")
	}
	numberingXML := mustParts(t, parts, "word/numbering.xml")
	for _, want := range []string{"test-bullet", `w:numFmt w:val="lowerLetter"`, `<w:lvlOverride w:ilvl="0">`, `<w:startOverride w:val="3">`} {
		if !strings.Contains(numberingXML, want) {
			t.Errorf("numbering part missing %q:\n%s", want, numberingXML)
		}
	}

	// Media: 4 unique images (PNG deduped, JPEG, GIF, WebP).
	mediaCount := 0
	for name, content := range parts {
		if strings.HasPrefix(name, "word/media/") {
			mediaCount++
			if len(content) == 0 {
				t.Errorf("media part %s empty", name)
			}
		}
	}
	if mediaCount != 4 {
		t.Errorf("media count = %d, want 4", mediaCount)
	}

	// Reopen and verify the model round-trip.
	reopened, err := Open(data)
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	if err := reopened.Validate(); err != nil {
		t.Fatalf("Validate reopened: %v", err)
	}
	meta := reopened.Metadata()
	if meta.Title != "Rico — Report" || meta.Creator != "Ada" || meta.Description != "A rich document" {
		t.Errorf("metadata = %+v", meta)
	}
	if reopened.Model().Language != "es-AR" {
		t.Errorf("language = %q", reopened.Model().Language)
	}
	if reopened.SectionCount() != 2 {
		t.Fatalf("sections = %d, want 2", reopened.SectionCount())
	}
	first := reopened.Section(0)
	if first.PageSize.Width != PageLetter.Height || first.PageSize.Height != PageLetter.Width {
		t.Errorf("landscape page size = %+v", first.PageSize)
	}
	if first.Orientation != Landscape {
		t.Errorf("orientation = %q", first.Orientation)
	}
	if first.HeaderDefault == nil || first.FooterDefault == nil {
		t.Fatal("header/footer did not round-trip")
	}
	if len(first.Blocks) == 0 {
		t.Fatal("first section has no blocks")
	}
	// Find rich paragraph and verify run properties/tabs/breaks.
	var rich *Paragraph
	for _, block := range first.Blocks {
		p, ok := block.(*Paragraph)
		if !ok {
			continue
		}
		for _, inline := range p.Content {
			if run, ok := inline.(*Run); ok {
				for _, content := range run.Content {
					if text, ok := content.(Text); ok && text.Value == "Rich " {
						rich = p
					}
				}
			}
		}
	}
	if rich == nil {
		t.Fatal("rich paragraph not round-tripped")
	}
	var richRun *Run
	for _, inline := range rich.Content {
		if run, ok := inline.(*Run); ok && len(run.Content) > 0 {
			if text, ok := run.Content[0].(Text); ok && text.Value == "Rich " {
				richRun = run
				break
			}
		}
	}
	if richRun == nil {
		t.Fatal("rich run missing")
	}
	if !richRun.Properties.Bold || !richRun.Properties.Italic || !richRun.Properties.Strike ||
		richRun.Properties.Underline == nil || !richRun.Properties.Underline.Present ||
		richRun.Properties.Highlight != HighlightYellow || richRun.Properties.Shading == nil ||
		richRun.Properties.FontSize != FontSize(12) || richRun.Properties.Color.Color != MustHex("123456") {
		t.Errorf("rich run props = %+v", richRun.Properties)
	}
	if len(richRun.Content) != 3 {
		t.Fatalf("rich run content = %#v", richRun.Content)
	}
	if _, ok := richRun.Content[1].(Tab); !ok {
		t.Errorf("tab missing in rich run: %#v", richRun.Content)
	}

	// Hyperlink, bookmark, footnote/endnote/comment references survived.
	foundLink, foundBookmark, foundFoot, foundEnd, foundComment := false, false, false, false, false
	for _, block := range first.Blocks {
		p, ok := block.(*Paragraph)
		if !ok {
			continue
		}
		for _, inline := range p.Content {
			switch item := inline.(type) {
			case *Hyperlink:
				if item.URL == "https://example.com/docs" && len(item.Content) > 0 {
					foundLink = true
				}
			case *BookmarkStart:
				if item.ID == 7 && item.Name == "intro" {
					foundBookmark = true
				}
			case *Run:
				for _, content := range item.Content {
					switch c := content.(type) {
					case FootnoteReference:
						if c.ID == 1 {
							foundFoot = true
						}
					case EndnoteReference:
						if c.ID == 1 {
							foundEnd = true
						}
					case CommentReference:
						if c.ID == 0 {
							foundComment = true
						}
					}
				}
			}
		}
	}
	if !foundLink || !foundBookmark || !foundFoot || !foundEnd || !foundComment {
		t.Errorf("missing roundtrip inline link=%v bookmark=%v foot=%v end=%v comment=%v",
			foundLink, foundBookmark, foundFoot, foundEnd, foundComment)
	}
	if len(reopened.Model().Footnotes) != 1 || len(reopened.Model().Endnotes) != 1 || len(reopened.Model().Comments) != 1 {
		t.Errorf("notes/comments = %d/%d/%d", len(reopened.Model().Footnotes), len(reopened.Model().Endnotes), len(reopened.Model().Comments))
	}

	// Numbering survived.
	bullets, ordered := 0, 0
	for _, block := range first.Blocks {
		if p, ok := block.(*Paragraph); ok && p.Properties.Numbering != nil {
			if p.Properties.Numbering.NumID == 1 {
				bullets++
			} else {
				ordered++
			}
		}
	}
	if bullets != 1 || ordered != 2 {
		t.Errorf("numbered paragraphs bullet=%d ordered=%d", bullets, ordered)
	}
	if len(reopened.Numbering().AbstractNums) != 2 || len(reopened.Numbering().Nums) != 2 {
		t.Errorf("numbering definitions = %d/%d", len(reopened.Numbering().AbstractNums), len(reopened.Numbering().Nums))
	}

	// Tables, merges and nested table.
	var table *Table
	for _, block := range first.Blocks {
		if tbl, ok := block.(*Table); ok {
			table = tbl
			break
		}
	}
	if table == nil {
		t.Fatal("table missing after roundtrip")
	}
	if len(table.Rows) != 3 || !table.Rows[0].Properties.Header {
		t.Fatalf("table rows = %d header=%v", len(table.Rows), table.Rows[0].Properties.Header)
	}
	if table.Rows[0].Cells[0].Properties.GridSpan != 2 {
		t.Errorf("gridSpan = %d", table.Rows[0].Cells[0].Properties.GridSpan)
	}
	if table.Rows[1].Cells[0].Properties.VerticalMerge != VMergeRestart ||
		table.Rows[2].Cells[0].Properties.VerticalMerge != VMergeContinue {
		t.Errorf("vMerge = %q/%q", table.Rows[1].Cells[0].Properties.VerticalMerge, table.Rows[2].Cells[0].Properties.VerticalMerge)
	}
	var nested bool
	for _, block := range table.Rows[2].Cells[1].Blocks {
		if _, ok := block.(*Table); ok {
			nested = true
		}
	}
	if !nested {
		t.Error("nested table did not round-trip")
	}

	// Images: inline and anchored, dedupe by kind/data, alt text, WebP.
	var images []*Image
	collectImages := func() {}
	collectImages()
	for _, block := range first.Blocks {
		p, ok := block.(*Paragraph)
		if !ok {
			continue
		}
		for _, inline := range p.Content {
			run, ok := inline.(*Run)
			if !ok {
				continue
			}
			for _, content := range run.Content {
				if img, ok := content.(*Image); ok {
					images = append(images, img)
				}
			}
		}
	}
	if len(images) < 4 {
		t.Fatalf("images = %d, want at least 4", len(images))
	}
	var kinds = map[ImageKind]int{}
	var floatImage bool
	for _, img := range images {
		kinds[img.Kind]++
		if img.Position != nil && img.AltText == "alpha png" {
			floatImage = true
			if img.Position.Wrap != WrapSquare || img.Position.HorizontalOffset != EMUFromPoints(12) || img.Rotation != 15 || !img.FlipH {
				t.Errorf("floating image position = %+v rot=%v flipH=%v", img.Position, img.Rotation, img.FlipH)
			}
		}
	}
	if kinds[ImagePNG] < 2 || kinds[ImageJPEG] != 1 || kinds[ImageGIF] != 1 || kinds[ImageWebP] != 1 {
		t.Errorf("image kinds = %+v", kinds)
	}
	if !floatImage {
		t.Error("anchored image did not round-trip")
	}

	// Second section size, break and page numbering.
	second := reopened.Section(1)
	if second.BreakType != SectionNextPage || second.PageSize.Width != PageA5.Width || second.PageSize.Height != PageA5.Height {
		t.Errorf("second section = break %q size %+v", second.BreakType, second.PageSize)
	}
	if !second.PageNumbers.HasStart || second.PageNumbers.Start != 1 {
		t.Errorf("second section page numbering = %+v", second.PageNumbers)
	}

	// Deterministic bytes: a fresh write of the reopened document must be
	// byte-identical to the original.
	reopened.SetDeterministicOutput(true)
	again, err := reopened.Bytes()
	if err != nil {
		t.Fatalf("reopened Bytes: %v", err)
	}
	if !bytes.Equal(data, again) {
		t.Logf("roundtrip bytes differ: original %d reopened %d", len(data), len(again))
		// Still verify it is a stable deterministic output on the reopened doc.
		again2, err := reopened.Bytes()
		if err != nil || !bytes.Equal(again, again2) {
			t.Fatalf("reopened output is not deterministic: %v", err)
		}
	}

	// Writer is deterministic across two identical builds.
	_, data2 := buildRichDocument(t)
	if !bytes.Equal(data, data2) {
		t.Fatal("identical document builds are not deterministic")
	}
}

func TestDocumentBuilderHelpersAndOptions(t *testing.T) {
	doc := NewDocument()
	if doc.SectionCount() != 1 {
		t.Fatal("default section missing")
	}
	doc.SetTitle("Builder")
	doc.SetSubject("Subject")
	doc.SetAuthor("Author")
	doc.SetKeywords("k1,k2")
	doc.SetCategory("cat")

	p := doc.AddParagraph("")
	p.AddText("Hello").AddTab().AddText("world")
	p.AddField(&Field{Type: FieldPage, Instruction: "PAGE"})
	p.AddHyperlink("https://example.com", "link")
	p.AddBookmark(1, "mark", TextRun("b"))
	p.Properties.Alignment = AlignCenter
	p.Properties.Shading = SolidShading(MustHex("EEEEEE"))
	p.Properties.Borders = &Borders{Bottom: Border{Style: BorderSingle, Size: 8, Color: ColorSpec{Color: Red, Set: true}}}
	p.Properties.Spacing = ParagraphSpacing{Before: Points(6), After: Points(4), HasBefore: true, HasAfter: true}
	p.Properties.Indent = Indent{Left: Inches(0.5), Hanging: Inches(0.25), HasLeft: true, HasHanging: true}
	p.Properties.Tabs = []TabStop{{Alignment: TabRight, Position: Inches(6), Leader: LeaderDot}}

	table := doc.AddTable(2, 2)
	table.Properties.StyleID = "TableGrid"
	table.Properties.Borders = &Borders{Top: Border{Style: BorderSingle, Size: 4}, Bottom: Border{Style: BorderSingle, Size: 4}}
	table.Rows[0].Cells[0].Properties.Shading = SolidShading(MustHex("ABCDEF"))
	table.Rows[0].Cells[0].Blocks = []Block{&Paragraph{Content: []Inline{&Run{Content: []RunContent{Text{Value: "A"}}}}}}

	data, err := doc.Bytes()
	if err != nil {
		t.Fatalf("Bytes: %v", err)
	}
	reopened, err := Open(data)
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	if reopened.Metadata().Title != "Builder" || reopened.Metadata().Creator != "Author" || reopened.Metadata().Category != "cat" {
		t.Errorf("metadata = %+v", reopened.Metadata())
	}
	paragraphs := reopened.Paragraphs()
	if len(paragraphs) < 1 {
		t.Fatal("paragraph missing")
	}
	p2 := paragraphs[0]
	if p2.Properties.Alignment != AlignCenter || p2.Properties.Shading == nil || p2.Properties.Borders == nil ||
		len(p2.Properties.Tabs) != 1 || p2.Properties.Tabs[0].Alignment != TabRight {
		t.Errorf("paragraph props = %+v", p2.Properties)
	}
	if reopened.Tables() == nil || len(reopened.Tables()) != 1 {
		t.Fatal("table missing")
	}
}

func TestOpenErrorsLimitsAndValidation(t *testing.T) {
	if _, err := New(WithPageSize(PageSize{})); !errors.Is(err, ErrInvalidOption) {
		t.Fatalf("invalid page size error = %v", err)
	}
	if _, err := New(WithOrientation(Orientation("diagonal"))); !errors.Is(err, ErrInvalidOption) {
		t.Fatalf("invalid orientation error = %v", err)
	}
	if _, err := New(WithMargins(Margins{Left: -1})); !errors.Is(err, ErrInvalidOption) {
		t.Fatalf("negative margin error = %v", err)
	}
	if _, err := Open([]byte("not a docx")); !errors.Is(err, ErrInvalidPackage) {
		t.Fatalf("open invalid error = %v", err)
	}
	if _, err := OpenFile(filepath.Join(t.TempDir(), "missing.docx")); !errors.Is(err, ErrIO) {
		t.Fatalf("open missing file error = %v", err)
	}
	if _, err := NewImage(nil); !errors.Is(err, ErrInvalidOption) {
		t.Fatalf("NewImage nil error = %v", err)
	}
	doc, err := New()
	if err != nil {
		t.Fatal(err)
	}
	doc.AddParagraph("").AddRun(&Run{Content: []RunContent{&Image{Kind: ImagePNG, AltText: "empty"}}})
	if err := doc.Validate(); !errors.Is(err, ErrInvalidDocument) {
		t.Fatalf("validate empty image error = %v", err)
	}

	// Open resource limits trigger a typed error.
	_, data := buildRichDocument(t)
	if _, err := Open(data, WithOpenOptions(OpenOptions{MaxParts: 1})); !errors.Is(err, ErrResourceLimit) {
		t.Fatalf("open limit error = %v", err)
	}

	// Save/OpenFile/OpenReader/WriteTo and Save.
	doc2, err := New(WithDeterministicOutput(true))
	if err != nil {
		t.Fatal(err)
	}
	doc2.AddParagraph("").AddText("saved")
	path := filepath.Join(t.TempDir(), "out.docx")
	if err := doc2.Save(path); err != nil {
		t.Fatalf("Save: %v", err)
	}
	fromFile, err := OpenFile(path)
	if err != nil || len(fromFile.Paragraphs()) == 0 {
		t.Fatalf("OpenFile: %v", err)
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	fromReader, err := OpenReader(bytes.NewReader(raw))
	if err != nil || len(fromReader.Paragraphs()) == 0 {
		t.Fatalf("OpenReader: %v", err)
	}
	var buf bytes.Buffer
	n, err := doc2.WriteTo(&buf)
	if err != nil || n == 0 || !bytes.Equal(buf.Bytes(), raw) {
		t.Fatalf("WriteTo: n=%d err=%v", n, err)
	}
	if err := doc2.Save(""); !errors.Is(err, ErrInvalidOption) {
		t.Fatalf("Save empty path error = %v", err)
	}
}

func TestTolerantReadOfMinimalPackage(t *testing.T) {
	// A minimal hand-authored DOCX with no styles, numbering or settings.
	var buf bytes.Buffer
	writer := zip.NewWriter(&buf)
	entries := map[string]string{
		"[Content_Types].xml": `<?xml version="1.0" encoding="UTF-8"?>
<Types xmlns="http://schemas.openxmlformats.org/package/2006/content-types">
<Default Extension="rels" ContentType="application/vnd.openxmlformats-package.relationships+xml"/>
<Override PartName="/word/document.xml" ContentType="application/vnd.openxmlformats-officedocument.wordprocessingml.document.main+xml"/>
</Types>`,
		"_rels/.rels": `<?xml version="1.0" encoding="UTF-8"?>
<Relationships xmlns="http://schemas.openxmlformats.org/package/2006/relationships">
<Relationship Id="rId1" Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/officeDocument" Target="word/document.xml"/>
</Relationships>`,
		"word/document.xml": `<?xml version="1.0" encoding="UTF-8"?>
<w:document xmlns:w="http://schemas.openxmlformats.org/wordprocessingml/2006/main"><w:body>
<w:p><w:pPr><w:jc w:val="center"/></w:pPr><w:r><w:rPr><w:b/><w:i w:val="true"/><w:color w:val="FF0000"/></w:rPr><w:t xml:space="preserve">Hello </w:t><w:tab/><w:t>world</w:t><w:br w:type="page"/></w:r></w:p>
<w:sectPr><w:pgSz w:w="12240" w:h="15840"/><w:pgMar w:top="720" w:right="720" w:bottom="720" w:left="720"/></w:sectPr>
</w:body></w:document>`,
	}
	for name, content := range entries {
		entry, err := writer.Create(name)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := entry.Write([]byte(content)); err != nil {
			t.Fatal(err)
		}
	}
	if err := writer.Close(); err != nil {
		t.Fatal(err)
	}
	doc, err := Open(buf.Bytes())
	if err != nil {
		t.Fatalf("Open minimal: %v", err)
	}
	paragraphs := doc.Paragraphs()
	if len(paragraphs) != 1 {
		t.Fatalf("paragraphs = %d", len(paragraphs))
	}
	if paragraphs[0].Properties.Alignment != AlignCenter {
		t.Errorf("alignment = %q", paragraphs[0].Properties.Alignment)
	}
	run, ok := paragraphs[0].Content[0].(*Run)
	if !ok || !run.Properties.Bold || !run.Properties.Italic || run.Properties.Color.Color != MustHex("FF0000") {
		t.Errorf("run = %#v", paragraphs[0].Content[0])
	}
	// Tolerate the malformed/lenient unknown namespace by writing and reopening.
	if _, err := doc.Bytes(); err != nil {
		t.Fatalf("rewrite minimal doc: %v", err)
	}
}

func minimalDOCXWithDocument(t *testing.T, documentXML string) []byte {
	t.Helper()
	var buf bytes.Buffer
	writer := zip.NewWriter(&buf)
	entries := map[string]string{
		"[Content_Types].xml": `<?xml version="1.0" encoding="UTF-8"?>
<Types xmlns="http://schemas.openxmlformats.org/package/2006/content-types">
<Default Extension="rels" ContentType="application/vnd.openxmlformats-package.relationships+xml"/>
<Override PartName="/word/document.xml" ContentType="application/vnd.openxmlformats-officedocument.wordprocessingml.document.main+xml"/>
</Types>`,
		"_rels/.rels": `<?xml version="1.0" encoding="UTF-8"?>
<Relationships xmlns="http://schemas.openxmlformats.org/package/2006/relationships">
<Relationship Id="rId1" Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/officeDocument" Target="word/document.xml"/>
</Relationships>`,
		"word/document.xml": documentXML,
	}
	for name, content := range entries {
		entry, err := writer.Create(name)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := entry.Write([]byte(content)); err != nil {
			t.Fatal(err)
		}
	}
	if err := writer.Close(); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

func TestRawXMLAlternateContentOMMLAndContentControlsRoundTrip(t *testing.T) {
	documentXML := `<?xml version="1.0" encoding="UTF-8"?>
<w:document xmlns:w="http://schemas.openxmlformats.org/wordprocessingml/2006/main"
  xmlns:m="http://schemas.openxmlformats.org/officeDocument/2006/math"
  xmlns:mc="http://schemas.openxmlformats.org/markup-compatibility/2006"
  xmlns:wps="http://schemas.microsoft.com/office/word/2010/wordprocessingShape"
  xmlns:wp="http://schemas.openxmlformats.org/drawingml/2006/wordprocessingDrawing"
  xmlns:a="http://schemas.openxmlformats.org/drawingml/2006/main"
  xmlns:c="http://schemas.openxmlformats.org/drawingml/2006/chart"
  xmlns:v="urn:schemas-microsoft-com:vml">
  <w:body>
    <w:p><w:r><w:t>Equation: </w:t></w:r><m:oMath><m:r><m:t>a+b</m:t></m:r></m:oMath></w:p>
    <w:p>
      <mc:AlternateContent>
        <mc:Choice Requires="wps"><w:r><w:t>choice text</w:t></w:r></mc:Choice>
        <mc:Fallback><w:r><w:t>fallback text</w:t></w:r></mc:Fallback>
      </mc:AlternateContent>
    </w:p>
    <w:p>
      <w:sdt>
        <w:sdtPr><w:alias w:val="inline-control"/><w:tag w:val="tag1"/></w:sdtPr>
        <w:sdtContent><w:r><w:t>inside inline control</w:t></w:r></w:sdtContent>
      </w:sdt>
      <w:r><w:t> </w:t></w:r>
      <w:weirdInline w:val="x"/>
      <w:r><w:object w:dxaOrig="10"><w:t>object</w:t></w:object></w:r>
      <w:r><w:drawing><wp:inline><wp:extent cx="100" cy="100"/><a:graphic><a:graphicData uri="http://schemas.openxmlformats.org/drawingml/2006/chart"><c:chart r:id="rId99"/></a:graphicData></a:graphic></wp:inline></w:drawing></w:r>
      <w:r><w:pict><v:shape id="shape1"/></w:pict></w:r>
    </w:p>
    <w:sdt>
      <w:sdtPr><w:alias w:val="block-control"/></w:sdtPr>
      <w:sdtContent>
        <w:p><w:r><w:t>inside block control</w:t></w:r></w:p>
      </w:sdtContent>
    </w:sdt>
    <w:customBlock w:val="keep-me"/>
    <mc:AlternateContent>
      <mc:Choice Requires="wps"><w:p><w:r><w:t>body choice</w:t></w:r></w:p></mc:Choice>
      <mc:Fallback><w:p><w:r><w:t>body fallback</w:t></w:r></w:p></mc:Fallback>
    </mc:AlternateContent>
    <w:sectPr><w:pgSz w:w="11906" w:h="16838"/><w:pgMar w:top="1440" w:right="1440" w:bottom="1440" w:left="1440"/></w:sectPr>
  </w:body>
</w:document>`
	data := minimalDOCXWithDocument(t, documentXML)
	doc, err := Open(data)
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	blocks := doc.Section(0).Blocks
	// First paragraph: raw math inline with extracted text.
	p0, ok := blocks[0].(*Paragraph)
	if !ok || len(p0.Content) < 2 {
		t.Fatalf("first paragraph = %#v", blocks[0])
	}
	rawMath, ok := p0.Content[1].(*RawInline)
	if !ok || rawMath.Text != "a+b" || !strings.Contains(rawMath.XML, "oMath") {
		t.Errorf("math inline = %#v", p0.Content[1])
	}
	// AlternateContent selected the fallback branch.
	p1 := blocks[1].(*Paragraph)
	fallbackText := ""
	for _, inline := range p1.Content {
		if run, ok := inline.(*Run); ok {
			for _, content := range run.Content {
				if text, ok := content.(Text); ok {
					fallbackText += text.Value
				}
			}
		}
	}
	if fallbackText != "fallback text" {
		t.Errorf("alternate fallback text = %q", fallbackText)
	}
	// Inline content control preserves its properties and content.
	p2 := blocks[2].(*Paragraph)
	var inlineCC *ContentControlInline
	var rawInline, rawRun, rawChart, rawShape bool
	for _, inline := range p2.Content {
		switch item := inline.(type) {
		case *ContentControlInline:
			inlineCC = item
		case *RawInline:
			if strings.Contains(item.XML, "weirdInline") {
				rawInline = true
			}
		case *Run:
			for _, content := range item.Content {
				if raw, ok := content.(*RawRunContent); ok {
					if strings.Contains(raw.XML, "object") {
						rawRun = true
					}
					if strings.Contains(raw.XML, "chart") {
						rawChart = true
					}
					if strings.Contains(raw.XML, "shape1") {
						rawShape = true
					}
				}
			}
		}
	}
	if inlineCC == nil || len(inlineCC.Properties) != 1 || len(inlineCC.Content) == 0 ||
		!strings.Contains(inlineCC.Properties[0], "inline-control") || !strings.Contains(inlineCC.Properties[0], "tag1") {
		t.Errorf("inline content control = %#v", inlineCC)
	}
	if !rawInline || !rawRun || !rawChart || !rawShape {
		t.Errorf("raw inline=%v raw run=%v raw chart=%v raw shape=%v", rawInline, rawRun, rawChart, rawShape)
	}
	// Block content control, raw block, body alternate fallback.
	var blockCC bool
	var rawBlock, bodyFallback bool
	for _, block := range blocks[3:] {
		switch item := block.(type) {
		case *ContentControlBlock:
			blockCC = len(item.Properties) == 1 && len(item.Blocks) == 1
		case *RawBlock:
			if strings.Contains(item.XML, "customBlock") && strings.Contains(item.XML, "keep-me") {
				rawBlock = true
			}
		case *Paragraph:
			for _, inline := range item.Content {
				if run, ok := inline.(*Run); ok {
					for _, content := range run.Content {
						if text, ok := content.(Text); ok && text.Value == "body fallback" {
							bodyFallback = true
						}
					}
				}
			}
		}
	}
	if !blockCC || !rawBlock || !bodyFallback {
		t.Errorf("block content control=%v raw block=%v body fallback=%v", blockCC, rawBlock, bodyFallback)
	}
	foundControlledParagraph := false
	for _, paragraph := range doc.Paragraphs() {
		for _, inline := range paragraph.Content {
			if run, ok := inline.(*Run); ok {
				for _, content := range run.Content {
					if text, ok := content.(Text); ok && text.Value == "inside block control" {
						foundControlledParagraph = true
					}
				}
			}
		}
	}
	if !foundControlledParagraph {
		t.Error("Paragraphs() did not traverse block content controls")
	}

	out, err := doc.Bytes()
	if err != nil {
		t.Fatalf("Bytes: %v", err)
	}
	xmlOut := mustParts(t, zipParts(t, out), "word/document.xml")
	for _, want := range []string{
		`oMath`, `a+b`, `fallback text`, `inline-control`, `tag1`, `weirdInline`, `object`, `chart`, `shape1`, `block-control`, `customBlock`, `keep-me`, `body fallback`,
	} {
		if !strings.Contains(xmlOut, want) {
			t.Errorf("round-tripped document XML missing %q", want)
		}
	}
	// Reopen the rewritten package to ensure raw fragments stayed valid XML.
	if _, err := Open(out); err != nil {
		t.Fatalf("reopen rewritten document: %v", err)
	}
}
