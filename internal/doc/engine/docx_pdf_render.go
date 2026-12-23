package engine

import (
	"bytes"
	"context"
	"fmt"
	"image"
	"image/color"
	_ "image/gif"
	_ "image/jpeg"
	"image/png"
	"math"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"time"

	"golang.org/x/image/bmp"
	_ "golang.org/x/image/tiff"
	"golang.org/x/image/webp"

	"fileforge-desktop/internal/document/fonts"
	docx "github.com/IvanDec0/go-docx/docx"
	"github.com/IvanDec0/go-pdfgen/pdfgen"
	"github.com/IvanDec0/go-vips/vips"
)

var docxFieldHyperlinkPattern = regexp.MustCompile(`HYPERLINK\s+"([^"]*)"`)

const docxPagePlaceholder = "{{pages}}"

// renderDOCXToPDF renders a WordprocessingML package into a PDF using the
// standalone docx parser and pdfgen. It supports sections (including basic
// multi-column layout), headers/footers, lists with real numbering, tables,
// images (with SVG rasterization), hyperlinks, fields, footnotes at the bottom
// of their page, endnotes, paragraph/run styles, font fallback for uncovered
// scripts, shading/borders and basic tracked-change acceptance.
func renderDOCXToPDF(ctx context.Context, inputPath, outputPath string) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	doc, err := docx.OpenFile(inputPath)
	if err != nil {
		return fmt.Errorf("open docx: %w", err)
	}
	defer doc.Close()
	renderer, err := newDOCXPDFRenderer(ctx, doc)
	if err != nil {
		return err
	}
	return renderer.run(outputPath)
}

type docxPDFRenderer struct {
	ctx    context.Context
	doc    *docx.Document
	pdf    *pdfgen.Document
	styles *docx.StyleSheet

	pageWidth, pageHeight     float64 // points
	marginTop, marginBottom   float64
	marginLeft, marginRight   float64
	pageBodyX, pageBodyWidth  float64
	columnGap, columnWidth    float64
	columnCount, columnIndex  int
	contentX, contentWidth    float64
	contentTop, contentBottom float64
	y                         float64
	currentPage               int // 1-based physical page
	currentSection            *docx.Section
	sectionStartPage          int
	sectionPageNumber         int
	pageNumberRestart         bool

	nextImageID        int
	footnoteOrder      []int
	footnoteSeen       map[int]bool
	footnoteQueued     map[int]bool
	pageFootnotes      []int
	pageFootnoteHeight float64
	inFootnoteRender   bool
	endnoteOrder       []int
	endnoteSeen        map[int]bool
	numberingState     map[int][9]int // numId -> counters per level
	fallbackFamily     string
	hasBookmarks       bool
}

func newDOCXPDFRenderer(ctx context.Context, doc *docx.Document) (*docxPDFRenderer, error) {
	section := doc.Section(0)
	width, height := pageDimensions(section)
	margins := sectionMargins(section)
	pdf, err := pdfgen.New(
		pdfgen.WithUnit(pdfgen.UnitPoint),
		pdfgen.WithCustomSize(width, height),
		pdfgen.WithMargins(float64(margins.Left)/20.0, float64(margins.Top)/20.0, float64(margins.Right)/20.0),
		pdfgen.WithAutoPageBreak(false, 0),
	)
	if err != nil {
		return nil, fmt.Errorf("create pdf: %w", err)
	}
	pdf.SetTitle(doc.Metadata().Title)
	if doc.Metadata().Creator != "" {
		pdf.SetAuthor(doc.Metadata().Creator)
	}
	pdf.SetCustomMetadata("Generator", "FileForge")
	pdf.SetViewerPreferences(pdfgen.ViewerPreferences{
		FitWindow:       true,
		DisplayDocTitle: doc.Metadata().Title != "",
	})
	if err := registerDOCXFonts(pdf); err != nil {
		return nil, err
	}
	fallback := registerFallbackFont(pdf)
	r := &docxPDFRenderer{
		ctx: ctx, doc: doc, pdf: pdf, styles: &doc.Model().Styles,
		footnoteSeen:   make(map[int]bool),
		footnoteQueued: make(map[int]bool),
		endnoteSeen:    make(map[int]bool),
		numberingState: make(map[int][9]int),
		fallbackFamily: fallback,
	}
	return r, nil
}

func registerDOCXFonts(pdf *pdfgen.Document) error {
	fontsToRegister := []struct {
		family string
		style  string
		file   string
	}{
		{"ffsans", "", "NotoSans-Regular.ttf"},
		{"ffsans", "B", "NotoSans-Bold.ttf"},
		{"ffsans", "I", "NotoSans-Italic.ttf"},
		{"ffsans", "BI", "NotoSans-BoldItalic.ttf"},
		{"ffserif", "", "NotoSerif-Regular.ttf"},
		{"ffserif", "B", "NotoSerif-Bold.ttf"},
		{"ffserif", "I", "NotoSerif-Italic.ttf"},
		{"ffserif", "BI", "NotoSerif-BoldItalic.ttf"},
		{"ffmono", "", "NotoSansMono-Regular.ttf"},
		{"ffmono", "B", "NotoSansMono-Bold.ttf"},
	}
	for _, entry := range fontsToRegister {
		data, err := fonts.Read(entry.file)
		if err != nil {
			return fmt.Errorf("load font %s: %w", entry.file, err)
		}
		if err := pdf.AddUTF8FontFromBytes(entry.family, entry.style, data); err != nil {
			return fmt.Errorf("register font %s: %w", entry.file, err)
		}
	}
	// Mono has no italic face: alias italic requests to regular/bold at render
	// time; pdfgen style lookup maps through fontFamily/style helper.
	return nil
}

// registerFallbackFont discovers a broad-coverage system font for scripts not
// covered by the bundled Noto Latin fonts (notably CJK). An explicit path can
// be supplied via FILEFORGE_DOCX_FALLBACK_FONT or DOCX2PDF_FALLBACK_FONT.
func registerFallbackFont(pdf *pdfgen.Document) string {
	for _, env := range []string{"FILEFORGE_DOCX_FALLBACK_FONT", "DOCX2PDF_FALLBACK_FONT", "DOCX2PDF_FONT"} {
		for _, candidate := range filepath.SplitList(os.Getenv(env)) {
			candidate = strings.TrimSpace(candidate)
			if candidate == "" {
				continue
			}
			if data, err := os.ReadFile(candidate); err == nil {
				if err := pdf.AddUTF8FontFromBytes("fffallback", "", data); err == nil {
					return "fffallback"
				}
			}
		}
	}
	candidates := []string{
		"/usr/share/fonts/truetype/wqy/wqy-zenhei.ttc",
		"/usr/share/fonts/truetype/wqy/wqy-microhei.ttc",
		"/usr/share/fonts/truetype/droid/DroidSansFallbackFull.ttf",
		"/usr/share/fonts/opentype/noto/NotoSansCJK-Regular.ttc",
		"/usr/share/fonts/noto-cjk/NotoSansCJK-Regular.ttc",
		"/usr/share/fonts/truetype/arphic/uming.ttc",
		`C:\Windows\Fonts\msyh.ttc`,
		`C:\Windows\Fonts\simsun.ttc`,
		`C:\Windows\Fonts\simhei.ttf`,
		`C:\Windows\Fonts\Deng.ttf`,
		`C:\Windows\Fonts\meiryo.ttc`,
		"/System/Library/Fonts/PingFang.ttc",
		"/System/Library/Fonts/Supplemental/Songti.ttc",
		"/Library/Fonts/Arial Unicode.ttf",
	}
	for _, candidate := range candidates {
		data, err := os.ReadFile(candidate)
		if err != nil || len(data) == 0 {
			continue
		}
		if err := pdf.AddUTF8FontFromBytes("fffallback", "", data); err == nil {
			return "fffallback"
		}
	}
	return ""
}

func pageDimensions(section *docx.Section) (float64, float64) {
	width, height := 595.28, 841.89
	if section != nil && section.PageSize.Width > 0 && section.PageSize.Height > 0 {
		width = float64(section.PageSize.Width) / 20.0
		height = float64(section.PageSize.Height) / 20.0
	}
	return width, height
}

func sectionMargins(section *docx.Section) docx.Margins {
	if section == nil {
		return docx.DefaultConfig().Margins
	}
	m := section.Margins
	if m == (docx.Margins{}) {
		m = docx.Margins{Top: docx.Inches(1), Bottom: docx.Inches(1), Left: docx.Inches(1), Right: docx.Inches(1), Header: docx.Inches(0.5), Footer: docx.Inches(0.5)}
	}
	return m
}

func (r *docxPDFRenderer) run(outputPath string) error {
	sections := r.doc.SectionCount()
	if sections == 0 {
		// Render an empty page so the PDF is valid.
		if err := r.startSection(nil, true); err != nil {
			return err
		}
	}
	for i := 0; i < sections; i++ {
		if err := r.ctx.Err(); err != nil {
			return err
		}
		section := r.doc.Section(i)
		newPage := i == 0 || section == nil || section.BreakType != docx.SectionContinuous
		if !newPage && i > 0 {
			// Continuous section: update geometry for following content on the
			// same page if possible.
			r.currentSection = section
			r.applySectionGeometry(section)
		} else {
			if err := r.startSection(section, true); err != nil {
				return err
			}
		}
		if section != nil {
			for _, block := range section.Blocks {
				if err := r.ctx.Err(); err != nil {
					return err
				}
				if err := r.renderBlock(block); err != nil {
					return err
				}
			}
		}
	}
	if err := r.flushPageFootnotes(); err != nil {
		return err
	}
	if err := r.renderNotes(); err != nil {
		return err
	}
	total := r.pdf.PageCount()
	if total < 1 {
		total = 1
	}
	r.pdf.RegisterAlias(docxPagePlaceholder, strconv.Itoa(total))
	if r.hasBookmarks {
		if err := r.pdf.SetPageMode(pdfgen.PageModeUseOutlines); err != nil {
			return fmt.Errorf("set page mode: %w", err)
		}
	}
	data, err := r.pdf.Bytes()
	if err != nil {
		return fmt.Errorf("finalize pdf: %w", err)
	}
	if err := writeFileAtomic(outputPath, data); err != nil {
		return err
	}
	return nil
}

func writeFileAtomic(path string, data []byte) error {
	// ConvertDOCX publishes from a sibling temp path and cleans it on error;
	// writing once here avoids leaving a partial file.
	return os.WriteFile(path, data, 0o644)
}

func (r *docxPDFRenderer) applySectionGeometry(section *docx.Section) {
	r.currentSection = section
	width, height := pageDimensions(section)
	r.pageWidth, r.pageHeight = width, height
	m := sectionMargins(section)
	r.marginTop = float64(m.Top) / 20.0
	r.marginBottom = float64(m.Bottom) / 20.0
	r.marginLeft = float64(m.Left) / 20.0
	r.marginRight = float64(m.Right) / 20.0
	r.pageBodyX = r.marginLeft
	r.pageBodyWidth = width - r.marginLeft - r.marginRight
	if r.pageBodyWidth < 18 {
		r.pageBodyWidth = width - 36
		r.pageBodyX = 18
	}
	r.contentTop = r.marginTop
	r.contentBottom = height - r.marginBottom
	if r.contentBottom <= r.contentTop+18 {
		r.contentBottom = height - 18
		r.contentTop = 18
	}
	columnCount := 1
	gap := 18.0
	if section != nil && section.Columns.Count > 1 {
		columnCount = section.Columns.Count
		if columnCount > 6 {
			columnCount = 6
		}
		if section.Columns.Space > 0 {
			gap = twipsToPoints(section.Columns.Space)
		}
	}
	columnWidth := (r.pageBodyWidth - gap*float64(columnCount-1)) / float64(columnCount)
	if columnWidth < 36 {
		columnCount = 1
		gap = 0
		columnWidth = r.pageBodyWidth
	}
	r.columnCount = columnCount
	r.columnGap = gap
	r.columnWidth = columnWidth
	r.setColumn(0)
}

func (r *docxPDFRenderer) setColumn(index int) {
	if r.columnCount <= 0 {
		r.columnCount = 1
	}
	if index < 0 {
		index = 0
	}
	if index >= r.columnCount {
		index = r.columnCount - 1
	}
	r.columnIndex = index
	r.contentX = r.pageBodyX + float64(index)*(r.columnWidth+r.columnGap)
	r.contentWidth = r.columnWidth
}

func (r *docxPDFRenderer) startSection(section *docx.Section, addPage bool) error {
	if err := r.flushPageFootnotes(); err != nil {
		return err
	}
	r.applySectionGeometry(section)
	r.currentSection = section
	if r.currentPage > 0 {
		if samePageSize(section, r.doc.Section(0)) {
			if err := r.pdf.AddPage(); err != nil {
				return err
			}
		} else {
			if err := r.pdf.AddPageFormat(pdfgen.Portrait, pdfgen.Size{Width: r.pageWidth, Height: r.pageHeight}); err != nil {
				return err
			}
		}
	} else {
		if err := r.pdf.AddPageFormat(pdfgen.Portrait, pdfgen.Size{Width: r.pageWidth, Height: r.pageHeight}); err != nil {
			return err
		}
	}
	r.currentPage = r.pdf.PageNo()
	r.sectionStartPage = r.currentPage
	r.pageNumberRestart = section != nil && section.PageNumbers.HasStart
	if r.pageNumberRestart {
		r.sectionPageNumber = section.PageNumbers.Start
	} else {
		r.sectionPageNumber = r.currentPage
	}
	r.setColumn(0)
	r.y = r.contentTop
	contentY := r.y
	if err := r.drawHeaderFooter(r.currentSection, r.sectionPageNumber, true); err != nil {
		return err
	}
	if err := r.drawHeaderFooter(r.currentSection, r.sectionPageNumber, false); err != nil {
		return err
	}
	r.setColumn(0)
	r.y = contentY
	return nil
}

func samePageSize(a, b *docx.Section) bool {
	if a == nil || b == nil {
		return true
	}
	aw, ah := pageDimensions(a)
	bw, bh := pageDimensions(b)
	return math.Abs(aw-bw) < 0.01 && math.Abs(ah-bh) < 0.01
}

func (r *docxPDFRenderer) newPage() error {
	if r.currentSection == nil {
		return r.startSection(r.doc.Section(0), true)
	}
	if err := r.flushPageFootnotes(); err != nil {
		return err
	}
	if samePageSize(r.currentSection, r.doc.Section(0)) {
		if err := r.pdf.AddPage(); err != nil {
			return err
		}
	} else {
		if err := r.pdf.AddPageFormat(pdfgen.Portrait, pdfgen.Size{Width: r.pageWidth, Height: r.pageHeight}); err != nil {
			return err
		}
	}
	r.currentPage = r.pdf.PageNo()
	if r.pageNumberRestart {
		r.sectionPageNumber = r.currentSection.PageNumbers.Start + (r.currentPage - r.sectionStartPage)
	} else {
		r.sectionPageNumber = r.currentPage
	}
	r.setColumn(0)
	r.y = r.contentTop
	contentY := r.y
	if err := r.drawHeaderFooter(r.currentSection, r.sectionPageNumber, true); err != nil {
		return err
	}
	if err := r.drawHeaderFooter(r.currentSection, r.sectionPageNumber, false); err != nil {
		return err
	}
	r.setColumn(0)
	r.y = contentY
	return nil
}

func (r *docxPDFRenderer) nextColumnOrPage() error {
	if r.columnIndex+1 < r.columnCount {
		r.setColumn(r.columnIndex + 1)
		r.y = r.contentTop
		return nil
	}
	return r.newPage()
}

func (r *docxPDFRenderer) availableBottom() float64 {
	bottom := r.contentBottom - r.pageFootnoteHeight
	if bottom < r.contentTop+12 {
		bottom = r.contentTop + 12
	}
	return bottom
}

func (r *docxPDFRenderer) ensureSpace(height float64) error {
	if r.y+height <= r.availableBottom()+0.01 {
		return nil
	}
	return r.nextColumnOrPage()
}

func (r *docxPDFRenderer) renderBlock(block docx.Block) error {
	switch b := block.(type) {
	case *docx.Paragraph:
		if b == nil {
			return nil
		}
		return r.renderParagraph(b, r.contentX, r.contentWidth, true)
	case *docx.Table:
		if b == nil {
			return nil
		}
		return r.renderTable(b)
	case *docx.ContentControlBlock:
		if b == nil {
			return nil
		}
		for _, nested := range b.Blocks {
			if err := r.renderBlock(nested); err != nil {
				return err
			}
		}
		return nil
	case *docx.RawBlock:
		return nil
	default:
		return nil
	}
}

type docxAtomKind int

const (
	atomText docxAtomKind = iota
	atomSpace
	atomNewline
	atomPageBreak
	atomColumnBreak
	atomImage
	atomFootnote
	atomEndnote
)

type docxAtom struct {
	kind       docxAtomKind
	text       string
	width      float64
	props      docx.RunProperties
	font       string
	style      string
	fontSize   float64
	color      pdfgen.Color
	shade      *pdfgen.Color
	link       string
	valign     docx.Valign
	image      *docx.Image
	footnoteID int
	endnoteID  int
}

type docxLine struct {
	atoms  []docxAtom
	width  float64
	height float64
	first  bool
}

type docxParagraphLayout struct {
	lines           []docxLine
	height          float64
	spacingBefore   float64
	spacingAfter    float64
	indentLeft      float64
	indentRight     float64
	hanging         float64
	firstLine       float64
	alignment       docx.Alignment
	shading         *docx.Shading
	borders         *docx.Borders
	numbering       *docx.NumberingRef
	marker          string
	markerProps     docx.RunProperties
	markerFont      string
	outlineLevel    int
	hasOutlineLevel bool
}

func (r *docxPDFRenderer) resolveParagraphStyle(styleID string) (docx.ParagraphProperties, docx.RunProperties) {
	pProps := r.styles.Defaults.Paragraph
	rProps := r.styles.Defaults.Run
	var chain []*docx.Style
	seen := map[string]bool{}
	id := styleID
	for id != "" && !seen[id] {
		seen[id] = true
		style := r.styles.Style(id)
		if style == nil {
			break
		}
		chain = append(chain, style)
		id = style.BasedOn
	}
	for i := len(chain) - 1; i >= 0; i-- {
		style := chain[i]
		if style.Paragraph != nil {
			pProps = mergeParagraphProperties(pProps, *style.Paragraph)
		}
		if style.Run != nil {
			rProps = mergeRunProperties(rProps, *style.Run)
		}
	}
	return pProps, rProps
}

func mergeParagraphProperties(base, over docx.ParagraphProperties) docx.ParagraphProperties {
	out := base
	if over.KeepNext {
		out.KeepNext = true
	}
	if over.KeepLines {
		out.KeepLines = true
	}
	if over.PageBreakBefore {
		out.PageBreakBefore = true
	}
	if over.Numbering != nil {
		out.Numbering = over.Numbering
	}
	if over.Borders != nil {
		out.Borders = over.Borders
	}
	if over.Shading != nil {
		out.Shading = over.Shading
	}
	if len(over.Tabs) > 0 {
		out.Tabs = append(append([]docx.TabStop(nil), out.Tabs...), over.Tabs...)
	}
	if over.Spacing.HasBefore || over.Spacing.Before != 0 {
		out.Spacing.Before = over.Spacing.Before
		out.Spacing.HasBefore = true
	}
	if over.Spacing.HasAfter || over.Spacing.After != 0 {
		out.Spacing.After = over.Spacing.After
		out.Spacing.HasAfter = true
	}
	if over.Spacing.HasLine || over.Spacing.Line != 0 {
		out.Spacing.Line = over.Spacing.Line
		out.Spacing.LineRule = over.Spacing.LineRule
		out.Spacing.HasLine = true
	}
	if over.Indent.HasLeft || over.Indent.Left != 0 {
		out.Indent.Left = over.Indent.Left
		out.Indent.HasLeft = true
	}
	if over.Indent.HasRight || over.Indent.Right != 0 {
		out.Indent.Right = over.Indent.Right
		out.Indent.HasRight = true
	}
	if over.Indent.HasFirstLine || over.Indent.FirstLine != 0 {
		out.Indent.FirstLine = over.Indent.FirstLine
		out.Indent.HasFirstLine = true
	}
	if over.Indent.HasHanging || over.Indent.Hanging != 0 {
		out.Indent.Hanging = over.Indent.Hanging
		out.Indent.HasHanging = true
	}
	if over.Alignment != "" {
		out.Alignment = over.Alignment
	}
	if over.HasOutlineLevel {
		out.OutlineLevel = over.OutlineLevel
		out.HasOutlineLevel = true
	}
	if over.RunProperties != nil {
		merged := mergeRunProperties(paragraphBaseRunProperties(out), *over.RunProperties)
		out.RunProperties = &merged
	}
	if over.Frame != nil {
		out.Frame = over.Frame
	}
	return out
}

func paragraphBaseRunProperties(p docx.ParagraphProperties) docx.RunProperties {
	if p.RunProperties != nil {
		return *p.RunProperties
	}
	return docx.RunProperties{}
}

func mergeRunProperties(base, over docx.RunProperties) docx.RunProperties {
	out := base
	if over.StyleID != "" {
		out.StyleID = over.StyleID
	}
	if over.Fonts.ASCII != "" {
		out.Fonts.ASCII = over.Fonts.ASCII
	}
	if over.Fonts.HighAnsi != "" {
		out.Fonts.HighAnsi = over.Fonts.HighAnsi
	}
	if over.Bold {
		out.Bold = true
	}
	if over.Italic {
		out.Italic = true
	}
	if over.Caps {
		out.Caps = true
	}
	if over.SmallCaps {
		out.SmallCaps = true
	}
	if over.Strike {
		out.Strike = true
	}
	if over.DoubleStrike {
		out.DoubleStrike = true
	}
	if over.Underline != nil && over.Underline.Present {
		out.Underline = over.Underline
	}
	if over.Color.Set || over.Color.Theme != "" || over.Color.Color != (docx.Color{}) || over.Color.Color.Auto {
		out.Color = over.Color
	}
	if over.Highlight != "" && over.Highlight != docx.HighlightNone {
		out.Highlight = over.Highlight
	}
	if over.Shading != nil {
		out.Shading = over.Shading
	}
	if over.FontSize != 0 {
		out.FontSize = over.FontSize
	}
	if over.FontSizeCS != 0 {
		out.FontSizeCS = over.FontSizeCS
	}
	if over.VerticalAlign != "" {
		out.VerticalAlign = over.VerticalAlign
	}
	if over.Language != (docx.Language{}) {
		out.Language = over.Language
	}
	if over.Vanish {
		out.Vanish = true
	}
	if over.Caps {
		out.Caps = true
	}
	return out
}

func (r *docxPDFRenderer) resolveRunProperties(paragraphRun docx.RunProperties, run *docx.Run) docx.RunProperties {
	props := paragraphRun
	if run != nil {
		props = mergeRunProperties(props, run.Properties)
		// Character style chain.
		id := run.Properties.StyleID
		if id == "" {
			id = props.StyleID
		}
		var chain []*docx.Style
		seen := map[string]bool{}
		for id != "" && !seen[id] {
			seen[id] = true
			style := r.styles.Style(id)
			if style == nil {
				break
			}
			chain = append(chain, style)
			id = style.BasedOn
		}
		for i := len(chain) - 1; i >= 0; i-- {
			if chain[i].Run != nil {
				props = mergeRunProperties(props, *chain[i].Run)
			}
		}
	}
	return props
}

func (r *docxPDFRenderer) fontFor(props docx.RunProperties) (family, style string, size float64, colorValue pdfgen.Color) {
	fontName := strings.TrimSpace(props.Fonts.ASCII)
	if fontName == "" {
		fontName = strings.TrimSpace(props.Fonts.HighAnsi)
	}
	lower := strings.ToLower(fontName)
	family = "ffsans"
	switch {
	case strings.Contains(lower, "mono"), strings.Contains(lower, "courier"), strings.Contains(lower, "consolas"), strings.Contains(lower, "menlo"):
		family = "ffmono"
	case strings.Contains(lower, "serif"), strings.Contains(lower, "times"), strings.Contains(lower, "georgia"), strings.Contains(lower, "cambria"), strings.Contains(lower, "garamond"), strings.Contains(lower, "roman"):
		family = "ffserif"
	}
	style = ""
	if props.Bold {
		style += "B"
	}
	if props.Italic {
		style += "I"
	}
	if family == "ffmono" && strings.Contains(style, "I") {
		style = strings.ReplaceAll(style, "I", "")
	}
	size = 11
	if props.FontSize > 0 {
		size = props.FontSize.Points()
	}
	// Resolve theme color when no explicit RGB color is present.
	rgb := docx.Color{R: 0, G: 0, B: 0}
	if props.Color.Set || props.Color.Color != (docx.Color{}) || props.Color.Color.Auto {
		rgb = props.Color.Color
	}
	if props.Color.Theme != "" && !props.Color.Set {
		if applied, ok := r.resolveThemeColor(props.Color); ok {
			rgb = applied
		}
	}
	colorValue = pdfgen.RGB(rgb.R, rgb.G, rgb.B)
	return family, style, size, colorValue
}

func (r *docxPDFRenderer) resolveThemeColor(spec docx.ColorSpec) (docx.Color, bool) {
	theme := r.doc.Model().Theme
	if theme == nil {
		return docx.Color{}, false
	}
	key := string(spec.Theme)
	switch spec.Theme {
	case docx.ThemeDark1:
		key = "dk1"
	case docx.ThemeLight1:
		key = "lt1"
	case docx.ThemeDark2:
		key = "dk2"
	case docx.ThemeLight2:
		key = "lt2"
	case docx.ThemeText1:
		key = "dk1"
	case docx.ThemeBackground1:
		key = "lt1"
	case docx.ThemeText2:
		key = "dk2"
	case docx.ThemeBackground2:
		key = "lt2"
	}
	if cs, ok := theme.Colors[key]; ok && cs.Set {
		return cs.Color, true
	}
	return docx.Color{}, false
}

func (r *docxPDFRenderer) shadeColor(props docx.RunProperties) *pdfgen.Color {
	if props.Shading != nil && props.Shading.Present {
		spec := props.Shading.Fill
		if !spec.Set && spec.Theme == "" && spec.Color == (docx.Color{}) {
			spec = props.Shading.Color
		}
		if applied, ok := r.resolveColorSpec(spec); ok {
			c := pdfgen.RGB(applied.R, applied.G, applied.B)
			return &c
		}
	}
	if props.Highlight != "" && props.Highlight != docx.HighlightNone {
		hex := docxHighlightHex(props.Highlight)
		if c, err := docx.Hex(hex); err == nil {
			pc := pdfgen.RGB(c.R, c.G, c.B)
			return &pc
		}
	}
	return nil
}

func (r *docxPDFRenderer) resolveColorSpec(spec docx.ColorSpec) (docx.Color, bool) {
	if spec.Set || spec.Color != (docx.Color{}) || spec.Color.Auto {
		if spec.Color.Auto {
			return docx.Black, true
		}
		return spec.Color, true
	}
	if spec.Theme != "" {
		return r.resolveThemeColor(spec)
	}
	return docx.Color{}, false
}

func docxHighlightHex(highlight docx.Highlight) string {
	switch highlight {
	case docx.HighlightBlack:
		return "000000"
	case docx.HighlightBlue:
		return "0000FF"
	case docx.HighlightCyan:
		return "00FFFF"
	case docx.HighlightGreen:
		return "008000"
	case docx.HighlightMagenta:
		return "FF00FF"
	case docx.HighlightRed:
		return "FF0000"
	case docx.HighlightYellow:
		return "FFFF00"
	case docx.HighlightWhite:
		return "FFFFFF"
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
		return "D3D3D3"
	default:
		return "FFFF00"
	}
}

func (r *docxPDFRenderer) resolveNumberingMarker(props docx.ParagraphProperties) (string, docx.RunProperties, string, float64) {
	if props.Numbering == nil {
		return "", docx.RunProperties{}, "", 0
	}
	numbering := r.doc.Numbering()
	if numbering == nil {
		return "", docx.RunProperties{}, "", 0
	}
	numID := props.Numbering.NumID
	levelIdx := props.Numbering.Level
	if levelIdx < 0 {
		levelIdx = 0
	}
	var num *docx.Num
	for _, candidate := range numbering.Nums {
		if candidate != nil && candidate.ID == numID {
			num = candidate
			break
		}
	}
	if num == nil {
		return "", docx.RunProperties{}, "", 0
	}
	var abstract *docx.AbstractNum
	for _, candidate := range numbering.AbstractNums {
		if candidate != nil && candidate.ID == num.AbstractNumID {
			abstract = candidate
			break
		}
	}
	if abstract == nil {
		return "", docx.RunProperties{}, "", 0
	}
	var level *docx.NumberingLevel
	for i := range abstract.Levels {
		if abstract.Levels[i].Level == levelIdx {
			level = &abstract.Levels[i]
			break
		}
	}
	for i := range num.LevelOverrides {
		if num.LevelOverrides[i].Level == levelIdx && num.LevelOverrides[i].LevelData != nil {
			level = num.LevelOverrides[i].LevelData
			break
		}
	}
	if level == nil {
		return "", docx.RunProperties{}, "", 0
	}
	if levelIdx > 8 {
		levelIdx = 8
	}
	counters := r.numberingState[numID]
	start := level.Start
	if start <= 0 {
		start = 1
	}
	if overrideStart := levelOverrideStart(num, levelIdx); overrideStart > 0 {
		start = overrideStart
	}
	if counters[levelIdx] == 0 && start > 0 && levelIdx == 0 {
		// initialized below
	}
	if counters[levelIdx] < start {
		counters[levelIdx] = start
	} else {
		counters[levelIdx]++
	}
	// Reset deeper levels when a higher level advances.
	for deeper := levelIdx + 1; deeper < len(counters); deeper++ {
		counters[deeper] = 0
	}
	r.numberingState[numID] = counters
	format := level.Format
	if format == "" {
		format = "decimal"
	}
	var marker string
	if strings.EqualFold(format, "bullet") {
		marker = level.Text
		if marker == "" {
			marker = "•"
		}
	} else {
		textTemplate := level.Text
		if textTemplate == "" {
			textTemplate = fmt.Sprintf("%%%d.", levelIdx+1)
		}
		marker = textTemplate
		for lv := 0; lv <= levelIdx; lv++ {
			if lv == levelIdx {
				token := fmt.Sprintf("%%%d", lv+1)
				value := counters[lv]
				if value == 0 {
					value = start
				}
				marker = strings.ReplaceAll(marker, token, formatCounter(value, format))
			} else {
				timerLevel := findNumberingLevel(abstract, num, lv)
				value := counters[lv]
				if value == 0 {
					value = 1
				}
				token := fmt.Sprintf("%%%d", lv+1)
				lfmt := "decimal"
				if timerLevel != nil && timerLevel.Format != "" {
					lfmt = timerLevel.Format
				}
				marker = strings.ReplaceAll(marker, token, formatCounter(value, lfmt))
			}
		}
	}
	suffix := level.Suffix
	if strings.EqualFold(suffix, "nothing") {
		marker += ""
	} else {
		marker += " "
	}
	runProps := docx.RunProperties{}
	if level.Run != nil {
		runProps = *level.Run
	}
	font := ""
	if idx := strings.Index(marker, " "); idx >= 0 {
		_ = idx
	}
	indent := float64(0)
	if level.Paragraph.Indent.HasHanging || level.Paragraph.Indent.Hanging != 0 {
		indent = float64(level.Paragraph.Indent.Hanging) / 20.0
	}
	return marker, runProps, font, indent
}

func levelOverrideStart(num *docx.Num, level int) int {
	for _, ov := range num.LevelOverrides {
		if ov.Level == level && ov.Start != nil {
			return *ov.Start
		}
	}
	return 0
}

func findNumberingLevel(abstract *docx.AbstractNum, num *docx.Num, level int) *docx.NumberingLevel {
	for i := range abstract.Levels {
		if abstract.Levels[i].Level == level {
			return &abstract.Levels[i]
		}
	}
	return nil
}

func formatCounter(value int, format string) string {
	switch strings.ToLower(format) {
	case "lowerletter":
		return romanOrLetter(value, false)
	case "upperletter":
		return strings.ToUpper(romanOrLetter(value, false))
	case "lowerroman":
		return lowerRoman(value)
	case "upperroman":
		return strings.ToUpper(lowerRoman(value))
	case "decimalzero":
		return fmt.Sprintf("%02d", value)
	default:
		return strconv.Itoa(value)
	}
}

func romanOrLetter(value int, _ bool) string {
	if value <= 0 {
		return ""
	}
	return string(rune('a' + (value-1)%26))
}

func lowerRoman(value int) string {
	if value <= 0 {
		return ""
	}
	values := []int{1000, 900, 500, 400, 100, 90, 50, 40, 10, 9, 5, 4, 1}
	symbols := []string{"m", "cm", "d", "cd", "c", "xc", "l", "xl", "x", "ix", "v", "iv", "i"}
	var b strings.Builder
	for i, v := range values {
		for value >= v {
			b.WriteString(symbols[i])
			value -= v
		}
	}
	return b.String()
}

func (r *docxPDFRenderer) layoutParagraph(p *docx.Paragraph) (*docxParagraphLayout, error) {
	pStyle, pRunStyle := r.resolveParagraphStyle(p.StyleID)
	props := mergeParagraphProperties(pStyle, p.Properties)
	paragraphRun := mergeRunProperties(pRunStyle, paragraphBaseRunProperties(props))
	marker, markerProps, markerFont, markerIndent := "", docx.RunProperties{}, "", 0.0
	if props.Numbering != nil {
		marker, markerProps, markerFont, markerIndent = r.resolveNumberingMarker(props)
	}
	indentLeft := twipsToPoints(props.Indent.Left)
	indentRight := twipsToPoints(props.Indent.Right)
	hanging := twipsToPoints(props.Indent.Hanging)
	firstLine := twipsToPoints(props.Indent.FirstLine)
	if marker != "" && indentLeft == 0 {
		indentLeft = 36
		hanging = 18
	}
	if markerIndent > 0 && hanging == 0 {
		hanging = markerIndent
	}
	align := props.Alignment
	if align == "" {
		align = docx.AlignLeft
	}
	layout := &docxParagraphLayout{
		indentLeft: indentLeft, indentRight: indentRight, hanging: hanging, firstLine: firstLine,
		alignment: align, shading: props.Shading, borders: props.Borders, numbering: props.Numbering,
		marker: marker, markerProps: markerProps, markerFont: markerFont,
		outlineLevel: props.OutlineLevel, hasOutlineLevel: props.HasOutlineLevel,
	}
	if props.Spacing.HasBefore || props.Spacing.Before != 0 {
		layout.spacingBefore = twipsToPoints(props.Spacing.Before)
	}
	if props.Spacing.HasAfter || props.Spacing.After != 0 {
		layout.spacingAfter = twipsToPoints(props.Spacing.After)
	}
	lineRule := props.Spacing.LineRule
	lineValue := props.Spacing.Line
	if !props.Spacing.HasLine && lineValue == 0 {
		lineRule = docx.LineAuto
		lineValue = 240
	}

	var atoms []docxAtom
	var err error
	if err := r.appendParagraphAtoms(p, paragraphRun, "", &atoms, 0, false); err != nil {
		return nil, err
	}
	_ = marker
	_ = err

	// Wrap atoms into lines.
	var lines []docxLine
	var current docxLine
	// Drop trailing spaces at flush time.
	trimTrailing := func(line *docxLine) {
		for len(line.atoms) > 0 && line.atoms[len(line.atoms)-1].kind == atomSpace {
			line.width -= line.atoms[len(line.atoms)-1].width
			line.atoms = line.atoms[:len(line.atoms)-1]
		}
	}
	firstLineFlag := true
	availableFirst := func() float64 {
		avail := r.contentWidth - indentLeft - indentRight
		if firstLineFlag {
			if hanging > 0 {
				avail = r.contentWidth - indentLeft - indentRight
			} else if firstLine > 0 {
				avail -= firstLine
			}
		}
		if avail < 18 {
			avail = 18
		}
		return avail
	}
	maxFont := func(atoms []docxAtom) float64 {
		max := 11.0
		for _, atom := range atoms {
			if atom.fontSize > max {
				max = atom.fontSize
			}
		}
		return max
	}
	lineHeightFor := func(atoms []docxAtom) float64 {
		base := maxFont(atoms)
		h := base * 1.2
		if lineRule == docx.LineExact || lineRule == docx.LineAtLeast {
			if lineValue > 0 {
				exact := twipsToPoints(docx.Twips(lineValue))
				if lineRule == docx.LineExact || exact > h {
					h = exact
				}
			}
		} else if lineValue > 0 {
			h = base * 1.2 * float64(lineValue) / 240.0
		}
		return h
	}
	for _, atom := range atoms {
		switch atom.kind {
		case atomNewline:
			trimTrailing(&current)
			current.height = lineHeightFor(current.atoms)
			lines = append(lines, current)
			current = docxLine{}
			firstLineFlag = false
		case atomPageBreak, atomColumnBreak:
			trimTrailing(&current)
			if len(current.atoms) > 0 {
				current.height = lineHeightFor(current.atoms)
				lines = append(lines, current)
				current = docxLine{}
			}
			lines = append(lines, docxLine{atoms: []docxAtom{{kind: atom.kind}}})
			firstLineFlag = false
		case atomSpace:
			if len(current.atoms) == 0 {
				continue
			}
			current.atoms = append(current.atoms, atom)
			current.width += atom.width
		default:
			avail := availableFirst()
			if len(current.atoms) > 0 && current.width+atom.width > avail+0.01 {
				trimTrailing(&current)
				current.height = lineHeightFor(current.atoms)
				lines = append(lines, current)
				current = docxLine{}
				firstLineFlag = false
				// Leading spaces are dropped on continuation lines.
				if atom.kind == atomSpace {
					continue
				}
			}
			if atom.width > avail && atom.kind == atomText {
				// Break an overlong word by runes.
				pieces := splitAtomByWidth(&atom, avail, current.width, r.pdf)
				for _, piece := range pieces {
					if len(current.atoms) > 0 && current.width+piece.width > avail+0.01 {
						trimTrailing(&current)
						current.height = lineHeightFor(current.atoms)
						lines = append(lines, current)
						current = docxLine{}
						firstLineFlag = false
					}
					current.atoms = append(current.atoms, piece)
					current.width += piece.width
				}
				continue
			}
			current.atoms = append(current.atoms, atom)
			current.width += atom.width
		}
	}
	if len(current.atoms) > 0 || len(lines) == 0 {
		trimTrailing(&current)
		current.height = lineHeightFor(current.atoms)
		if current.height <= 0 {
			current.height = 12
		}
		lines = append(lines, current)
	}
	for i := range lines {
		lines[i].first = i == 0
		if lines[i].height <= 0 {
			lines[i].height = lineHeightFor(lines[i].atoms)
		}
		if len(lines[i].atoms) == 1 && (lines[i].atoms[0].kind == atomPageBreak || lines[i].atoms[0].kind == atomColumnBreak) {
			lines[i].height = 0
		}
		layout.height += lines[i].height
	}
	layout.lines = lines
	return layout, nil
}

func splitAtomByWidth(atom *docxAtom, avail, already float64, pdf *pdfgen.Document) []docxAtom {
	var pieces []docxAtom
	runes := []rune(atom.text)
	start := 0
	for start < len(runes) {
		max := avail - already
		if max < 18 && already <= 0 {
			max = avail
		}
		width := 0.0
		end := start
		for end < len(runes) {
			w := measureRunWidth(pdf, atom.font, atom.style, atom.fontSize, string(runes[end]))
			if end > start && width+w > max {
				break
			}
			width += w
			end++
		}
		if end == start {
			end = start + 1
			width = measureRunWidth(pdf, atom.font, atom.style, atom.fontSize, string(runes[start]))
		}
		piece := *atom
		piece.text = string(runes[start:end])
		piece.width = width
		pieces = append(pieces, piece)
		start = end
		already = 0
	}
	return pieces
}

func measureRunWidth(pdf *pdfgen.Document, family, style string, size float64, text string) float64 {
	if text == "" {
		return 0
	}
	if family == "" {
		family = "ffsans"
	}
	_ = pdf.SetFont(family, style, size)
	return pdf.GetStringWidth(text)
}

func (r *docxPDFRenderer) appendParagraphAtoms(p *docx.Paragraph, paragraphRun docx.RunProperties, linkURL string, atoms *[]docxAtom, currentPage int, headerMode bool) error {
	for _, inline := range p.Content {
		if err := r.appendInlineAtoms(inline, paragraphRun, linkURL, atoms, currentPage, headerMode); err != nil {
			return err
		}
	}
	return nil
}

func (r *docxPDFRenderer) appendInlineAtoms(inline docx.Inline, paragraphRun docx.RunProperties, linkURL string, atoms *[]docxAtom, currentPage int, headerMode bool) error {
	switch item := inline.(type) {
	case *docx.Run:
		if item == nil || item.Deleted {
			return nil
		}
		props := r.resolveRunProperties(paragraphRun, item)
		if props.Vanish {
			return nil
		}
		family, style, size, color := r.fontFor(props)
		shade := r.shadeColor(props)
		for _, content := range item.Content {
			switch c := content.(type) {
			case docx.Text:
				r.appendTextAtoms(atoms, c.Value, props, family, style, size, color, shade, linkURL)
			case *docx.Text:
				if c != nil {
					r.appendTextAtoms(atoms, c.Value, props, family, style, size, color, shade, linkURL)
				}
			case docx.Tab:
				r.appendTextAtoms(atoms, "    ", props, family, style, size, color, shade, linkURL)
			case *docx.Tab:
				r.appendTextAtoms(atoms, "    ", props, family, style, size, color, shade, linkURL)
			case docx.Break:
				*atoms = append(*atoms, breakAtom(c.Type))
			case *docx.Break:
				if c != nil {
					*atoms = append(*atoms, breakAtom(c.Type))
				}
			case *docx.Image:
				if c != nil {
					*atoms = append(*atoms, docxAtom{kind: atomImage, image: c})
				}
			case docx.FootnoteReference:
				*atoms = append(*atoms, r.footnoteAtom(c.ID, props, family, style, size, color))
			case *docx.FootnoteReference:
				if c != nil {
					*atoms = append(*atoms, r.footnoteAtom(c.ID, props, family, style, size, color))
				}
			case docx.EndnoteReference:
				*atoms = append(*atoms, r.endnoteAtom(c.ID, props, family, style, size, color))
			case *docx.EndnoteReference:
				if c != nil {
					*atoms = append(*atoms, r.endnoteAtom(c.ID, props, family, style, size, color))
				}
			case docx.NoBreakHyphen, *docx.NoBreakHyphen:
				r.appendTextAtoms(atoms, "\u2011", props, family, style, size, color, shade, linkURL)
			case docx.SoftHyphen, *docx.SoftHyphen:
				// Ignore optional soft hyphens for rendering.
			case *docx.RawRunContent:
				if c != nil && c.Text != "" {
					r.appendTextAtoms(atoms, c.Text, props, family, style, size, color, shade, linkURL)
				}
			}
		}
	case *docx.Field:
		if item == nil {
			return nil
		}
		text, childLink := r.fieldText(item, currentPage, headerMode)
		if childLink != "" {
			linkURL = childLink
		}
		if text != "" {
			props := paragraphRun
			family, style, size, color := r.fontFor(props)
			r.appendTextAtoms(atoms, text, props, family, style, size, color, nil, linkURL)
		}
		if len(item.Result) > 0 && item.Type != docx.FieldPage && item.Type != docx.FieldNumPages && item.Type != docx.FieldDate && item.Type != docx.FieldTitle {
			for _, child := range item.Result {
				if err := r.appendInlineAtoms(child, paragraphRun, linkURL, atoms, currentPage, headerMode); err != nil {
					return err
				}
			}
		}
	case *docx.Hyperlink:
		if item == nil {
			return nil
		}
		url := item.URL
		if url == "" && item.Anchor != "" {
			url = "#" + item.Anchor
		}
		link := linkURL
		if url != "" {
			link = url
		}
		for _, child := range item.Content {
			if err := r.appendInlineAtoms(child, paragraphRun, link, atoms, currentPage, headerMode); err != nil {
				return err
			}
		}
	case *docx.ContentControlInline:
		if item == nil {
			return nil
		}
		for _, child := range item.Content {
			if err := r.appendInlineAtoms(child, paragraphRun, linkURL, atoms, currentPage, headerMode); err != nil {
				return err
			}
		}
	case *docx.RawInline:
		if item != nil && item.Text != "" {
			props := paragraphRun
			family, style, size, color := r.fontFor(props)
			r.appendTextAtoms(atoms, item.Text, props, family, style, size, color, nil, linkURL)
		}
	case *docx.BookmarkStart, *docx.BookmarkEnd, *docx.CommentRangeStart, *docx.CommentRangeEnd:
	}
	return nil
}

func breakAtom(typ docx.BreakType) docxAtom {
	switch typ {
	case docx.BreakPage:
		return docxAtom{kind: atomPageBreak}
	case docx.BreakColumn:
		return docxAtom{kind: atomColumnBreak}
	default:
		return docxAtom{kind: atomNewline}
	}
}

func (r *docxPDFRenderer) footnoteAtom(id int, props docx.RunProperties, family, style string, size float64, color pdfgen.Color) docxAtom {
	number := 1
	for idx, existing := range r.footnoteOrder {
		if existing == id {
			number = idx + 1
			break
		}
	}
	if !r.footnoteSeen[id] {
		r.footnoteSeen[id] = true
		r.footnoteOrder = append(r.footnoteOrder, id)
		number = len(r.footnoteOrder)
	}
	superscript := props
	superscript.VerticalAlign = docx.ValignSuperscript
	return docxAtom{
		kind: atomFootnote, footnoteID: id, text: strconv.Itoa(number), props: superscript,
		font: family, style: style, fontSize: size, color: color, valign: docx.ValignSuperscript,
	}
}

func (r *docxPDFRenderer) endnoteAtom(id int, props docx.RunProperties, family, style string, size float64, color pdfgen.Color) docxAtom {
	number := 1
	for idx, existing := range r.endnoteOrder {
		if existing == id {
			number = idx + 1
			break
		}
	}
	if !r.endnoteSeen[id] {
		r.endnoteSeen[id] = true
		r.endnoteOrder = append(r.endnoteOrder, id)
		number = len(r.endnoteOrder)
	}
	superscript := props
	superscript.VerticalAlign = docx.ValignSuperscript
	return docxAtom{
		kind: atomEndnote, endnoteID: id, text: strconv.Itoa(number), props: superscript,
		font: family, style: style, fontSize: size, color: color, valign: docx.ValignSuperscript,
	}
}

func (r *docxPDFRenderer) fieldText(field *docx.Field, currentPage int, headerMode bool) (string, string) {
	switch field.Type {
	case docx.FieldPage, docx.FieldSection:
		if currentPage <= 0 {
			currentPage = r.pdf.PageNo()
		}
		if currentPage <= 0 {
			currentPage = 1
		}
		return strconv.Itoa(currentPage), ""
	case docx.FieldNumPages, docx.FieldSectionPages:
		return docxPagePlaceholder, ""
	case docx.FieldDate:
		return time.Now().Format("2006-01-02"), ""
	case docx.FieldTime:
		return time.Now().Format("15:04"), ""
	case docx.FieldTitle:
		return r.doc.Metadata().Title, ""
	case docx.FieldHyperlink:
		if match := docxFieldHyperlinkPattern.FindStringSubmatch(field.Instruction); len(match) == 2 {
			return "", strings.TrimSpace(match[1])
		}
		return "", ""
	case docx.FieldFilename:
		return "", ""
	case docx.FieldTOC:
		return "", ""
	default:
		if field.Result != nil {
			var text strings.Builder
			for _, inline := range field.Result {
				text.WriteString(plainInlineText(inline))
			}
			if text.Len() > 0 {
				return text.String(), ""
			}
		}
		return "", ""
	}
}

func plainInlineText(inline docx.Inline) string {
	switch item := inline.(type) {
	case *docx.Run:
		if item == nil || item.Deleted {
			return ""
		}
		var b strings.Builder
		for _, content := range item.Content {
			if text, ok := content.(docx.Text); ok {
				b.WriteString(text.Value)
			}
		}
		return b.String()
	case *docx.Hyperlink:
		var b strings.Builder
		for _, child := range item.Content {
			b.WriteString(plainInlineText(child))
		}
		return b.String()
	default:
		return ""
	}
}

func (r *docxPDFRenderer) appendTextAtoms(atoms *[]docxAtom, value string, props docx.RunProperties, family, style string, size float64, color pdfgen.Color, shade *pdfgen.Color, link string) {
	if value == "" {
		return
	}
	value = strings.ReplaceAll(value, "\r\n", "\n")
	value = strings.ReplaceAll(value, "\r", "\n")
	parts := strings.Split(value, "\n")
	for i, part := range parts {
		if i > 0 {
			*atoms = append(*atoms, docxAtom{kind: atomNewline})
		}
		r.appendWrappedTextAtoms(atoms, part, props, family, style, size, color, shade, link)
	}
}

func (r *docxPDFRenderer) appendWrappedTextAtoms(atoms *[]docxAtom, text string, props docx.RunProperties, family, style string, size float64, color pdfgen.Color, shade *pdfgen.Color, link string) {
	valign := props.VerticalAlign
	start := 0
	for start < len(text) {
		isSpace := text[start] == ' ' || text[start] == '\t'
		end := start + 1
		for end < len(text) {
			nextSpace := text[end] == ' ' || text[end] == '\t'
			if nextSpace != isSpace {
				break
			}
			end++
		}
		chunk := text[start:end]
		if strings.TrimSpace(chunk) == "" {
			chunk = " "
			*atoms = append(*atoms, docxAtom{
				kind: atomSpace, text: " ", width: measureRunWidth(r.pdf, family, style, size, " "),
				props: props, font: family, style: style, fontSize: size, color: color, shade: shade, link: link, valign: valign,
			})
		} else {
			for _, piece := range r.coverageSegments(chunk, family, style) {
				*atoms = append(*atoms, docxAtom{
					kind: atomText, text: piece.text, width: measureRunWidth(r.pdf, piece.family, piece.style, size, piece.text),
					props: props, font: piece.family, style: piece.style, fontSize: size, color: color, shade: shade, link: link, valign: valign,
				})
			}
		}
		start = end
	}
}

type docxFontSegment struct {
	text, family, style string
}

// coverageSegments splits a text chunk by font glyph coverage so missing
// scripts (for example CJK when a fallback font is installed) use the
// configured fallback family without changing the rest of the run.
func (r *docxPDFRenderer) coverageSegments(text, family, style string) []docxFontSegment {
	familyFor := func(ch rune) (string, string) {
		if ch < 0x20 || ch == 0x7F {
			return family, style
		}
		if r.pdf.HasGlyph(family, style, ch) {
			return family, style
		}
		if r.fallbackFamily != "" && r.pdf.HasGlyph(r.fallbackFamily, "", ch) {
			return r.fallbackFamily, ""
		}
		return family, style
	}
	runes := []rune(text)
	if len(runes) == 0 {
		return nil
	}
	var segments []docxFontSegment
	start := 0
	curFamily, curStyle := familyFor(runes[0])
	for i := 1; i < len(runes); i++ {
		f, st := familyFor(runes[i])
		if f != curFamily || st != curStyle {
			segments = append(segments, docxFontSegment{text: string(runes[start:i]), family: curFamily, style: curStyle})
			start = i
			curFamily, curStyle = f, st
		}
	}
	segments = append(segments, docxFontSegment{text: string(runes[start:]), family: curFamily, style: curStyle})
	return segments
}

func twipsToPoints(value docx.Twips) float64 { return float64(value) / 20.0 }

type docxLineGeometry struct {
	lineX     float64
	available float64
	drawX     float64
}

type docxMarkerStyle struct {
	family string
	style  string
	size   float64
	color  pdfgen.Color
}

func (r *docxPDFRenderer) renderParagraph(p *docx.Paragraph, x, width float64, allowPageBreak bool) error {
	layout, err := r.layoutParagraph(p)
	if err != nil {
		return err
	}
	// PageBreakBefore.
	if p.Properties.PageBreakBefore && allowPageBreak {
		if err := r.newPage(); err != nil {
			return err
		}
	}
	if allowPageBreak && layout.spacingBefore > 0 {
		r.y += layout.spacingBefore
	}
	marker := r.resolveMarkerStyle(layout)
	firstLine := true
	for _, line := range layout.lines {
		if len(line.atoms) == 1 && line.atoms[0].kind == atomPageBreak {
			if allowPageBreak {
				if err := r.newPage(); err != nil {
					return err
				}
			}
			continue
		}
		if len(line.atoms) == 1 && line.atoms[0].kind == atomColumnBreak {
			if allowPageBreak {
				if err := r.nextColumnOrPage(); err != nil {
					return err
				}
			}
			continue
		}
		if err := r.reserveLineFootnotes(line, allowPageBreak); err != nil {
			return err
		}
		if firstLine && allowPageBreak && !r.inFootnoteRender && layout.hasOutlineLevel &&
			layout.outlineLevel >= 0 && layout.outlineLevel <= 8 {
			if title := strings.TrimSpace(p.PlainText()); title != "" {
				r.pdf.AddBookmark(layout.outlineLevel, title, r.currentPage, r.y)
				r.hasBookmarks = true
			}
		}
		geometry := computeLineGeometry(x, width, firstLine, line, layout)
		r.drawLineShading(layout, x, firstLine, geometry.available, line.height)
		r.drawLineNumberingMarker(layout, marker, x, firstLine, line.height)
		if err := r.drawLineAtoms(layout, line, x, width, geometry, allowPageBreak); err != nil {
			return err
		}
		r.drawParagraphBottomBorder(layout, x, width, line.height)
		r.y += line.height
		firstLine = false
	}
	if layout.spacingAfter > 0 {
		r.y += layout.spacingAfter
	}
	return nil
}

// resolveMarkerStyle resolves the numbering marker style (for color/size).
func (r *docxPDFRenderer) resolveMarkerStyle(layout *docxParagraphLayout) docxMarkerStyle {
	marker := docxMarkerStyle{family: "ffsans", size: 11.0, color: pdfgen.Black}
	if layout.marker != "" {
		mp := r.resolveRunProperties(layout.markerProps, nil)
		if layout.markerProps.FontSize != 0 {
			mp.FontSize = layout.markerProps.FontSize
		}
		marker.family, marker.style, marker.size, marker.color = r.fontFor(mp)
	}
	return marker
}

// reserveLineFootnotes reserves space for footnotes introduced by line,
// moving to the next column or page when the current one cannot hold both the
// line and its footnotes.
func (r *docxPDFRenderer) reserveLineFootnotes(line docxLine, allowPageBreak bool) error {
	if allowPageBreak && !r.inFootnoteRender {
		newNotes := r.newFootnoteIDs(line.atoms)
		moves := 0
		for {
			added := r.measureFootnoteIDs(newNotes)
			if r.y+line.height <= r.contentBottom-r.pageFootnoteHeight-added+0.01 {
				r.queueFootnotes(newNotes, added)
				break
			}
			beforePage, beforeColumn := r.currentPage, r.columnIndex
			if err := r.nextColumnOrPage(); err != nil {
				return err
			}
			moves++
			if r.currentPage == beforePage && r.columnIndex == beforeColumn || moves > 8 {
				newNotes = r.newFootnoteIDs(line.atoms)
				added = r.measureFootnoteIDs(newNotes)
				r.queueFootnotes(newNotes, added)
				break
			}
			newNotes = r.newFootnoteIDs(line.atoms)
		}
	} else if !r.inFootnoteRender {
		newNotes := r.newFootnoteIDs(line.atoms)
		if len(newNotes) > 0 {
			added := r.measureFootnoteIDs(newNotes)
			r.queueFootnotes(newNotes, added)
		}
	}
	return nil
}

func computeLineGeometry(x, width float64, firstLine bool, line docxLine, layout *docxParagraphLayout) docxLineGeometry {
	lineX := x + layout.indentLeft
	if firstLine && layout.hanging > 0 {
		lineX = x + layout.indentLeft - layout.hanging
	} else if firstLine && layout.firstLine > 0 {
		lineX = x + layout.indentLeft + layout.firstLine
	}
	available := width - layout.indentLeft - layout.indentRight
	if firstLine && layout.firstLine > 0 {
		available -= layout.firstLine
	}
	if layout.hanging > 0 && firstLine {
		// Hanging indent: text starts at indentLeft; marker sits in gutter.
		lineX = x + layout.indentLeft
	}
	drawX := lineX
	switch layout.alignment {
	case docx.AlignCenter:
		drawX = lineX + math.Max(0, (available-line.width)/2)
	case docx.AlignRight, docx.AlignEnd:
		drawX = lineX + math.Max(0, available-line.width)
	}
	return docxLineGeometry{lineX: lineX, available: available, drawX: drawX}
}

func (r *docxPDFRenderer) drawLineShading(layout *docxParagraphLayout, x float64, firstLine bool, available, lineHeight float64) {
	if layout.shading == nil {
		return
	}
	fill, ok := r.resolveColorSpec(layout.shading.Fill)
	if !ok {
		return
	}
	r.pdf.SetFillColor(pdfgen.RGB(fill.R, fill.G, fill.B))
	startX := x + layout.indentLeft
	if firstLine && layout.firstLine > 0 {
		startX += layout.firstLine
	}
	r.pdf.Rect(startX, r.y, available, lineHeight, pdfgen.PaintFill)
}

// drawLineNumberingMarker draws the numbering marker on the first line.
func (r *docxPDFRenderer) drawLineNumberingMarker(layout *docxParagraphLayout, marker docxMarkerStyle, x float64, firstLine bool, lineHeight float64) {
	if !firstLine || layout.marker == "" {
		return
	}
	markerX := x + layout.indentLeft - layout.hanging
	if layout.hanging <= 0 {
		markerX = x + layout.indentLeft - measureRunWidth(r.pdf, marker.family, marker.style, marker.size, layout.marker)
	}
	markerWidth := measureRunWidth(r.pdf, marker.family, marker.style, marker.size, layout.marker)
	// Draw right-aligned inside the hanging gutter when room allows.
	if layout.hanging > 0 {
		markerX = x + layout.indentLeft - markerWidth
		if markerX < x {
			markerX = x
		}
	}
	_ = r.pdf.SetFont(marker.family, marker.style, marker.size)
	r.pdf.SetTextColor(marker.color)
	baseline := r.y + lineHeight*0.8
	r.pdf.Text(markerX, baseline, layout.marker)
}

func (r *docxPDFRenderer) drawLineAtoms(layout *docxParagraphLayout, line docxLine, x, width float64, geometry docxLineGeometry, allowPageBreak bool) error {
	cursorX := geometry.drawX
	extraSpace := 0.0
	if layout.alignment == docx.AlignJustify && !line.first && len(line.atoms) > 0 {
		// Count spaces for justification (approximate evenly across spaces).
		spaces := 0
		for _, atom := range line.atoms {
			if atom.kind == atomSpace {
				spaces++
			}
		}
		if spaces > 0 {
			extraSpace = math.Max(0, geometry.available-line.width) / float64(spaces)
		}
	}
	for _, atom := range line.atoms {
		if atom.kind == atomImage {
			imageWidth, _ := docxImageSizePoints(atom.image)
			imageX := x + layout.indentLeft
			imageAvail := width - layout.indentLeft - layout.indentRight
			switch layout.alignment {
			case docx.AlignCenter:
				imageX += math.Max(0, (imageAvail-imageWidth)/2)
			case docx.AlignRight, docx.AlignEnd:
				imageX += math.Max(0, imageAvail-imageWidth)
			}
			if err := r.drawInlineImage(atom.image, imageX, r.y, line.height, allowPageBreak); err != nil {
				return err
			}
			continue
		}
		if atom.kind == atomSpace {
			cursorX += atom.width + extraSpace
			continue
		}
		if atom.kind != atomText && atom.kind != atomFootnote && atom.kind != atomEndnote {
			continue
		}
		family := atom.font
		if family == "" {
			family = "ffsans"
		}
		if atom.shade != nil {
			r.pdf.SetFillColor(*atom.shade)
			r.pdf.Rect(cursorX, r.y+line.height*0.12, atom.width, line.height*0.82, pdfgen.PaintFill)
		}
		_ = r.pdf.SetFont(family, atom.style, atom.fontSize)
		r.pdf.SetTextColor(atom.color)
		baseline := r.y + line.height*0.8
		if atom.valign == docx.ValignSuperscript || atom.props.VerticalAlign == docx.ValignSuperscript {
			baseline -= atom.fontSize * 0.35
		} else if atom.valign == docx.ValignSubscript || atom.props.VerticalAlign == docx.ValignSubscript {
			baseline += atom.fontSize * 0.25
		}
		r.pdf.Text(cursorX, baseline, atom.text)
		if atom.props.Underline != nil && atom.props.Underline.Present && atom.props.Underline.Style != docx.UnderlineNone {
			r.pdf.SetDrawColor(atom.color)
			r.pdf.SetLineWidth(0.6)
			lineY := baseline + atom.fontSize*0.12
			r.pdf.Line(cursorX, lineY, cursorX+atom.width, lineY)
		}
		if atom.props.Strike || atom.props.DoubleStrike {
			r.pdf.SetDrawColor(atom.color)
			r.pdf.SetLineWidth(0.6)
			lineY := baseline - atom.fontSize*0.3
			r.pdf.Line(cursorX, lineY, cursorX+atom.width, lineY)
		}
		if atom.link != "" {
			r.pdf.LinkURL(cursorX, r.y+line.height*0.1, atom.width, line.height*0.9, atom.link)
		}
		cursorX += atom.width + extraSpace
	}
	return nil
}

// drawParagraphBottomBorder draws the paragraph bottom border / horizontal
// rule on the last line.
func (r *docxPDFRenderer) drawParagraphBottomBorder(layout *docxParagraphLayout, x, width, lineHeight float64) {
	if layout.borders == nil || layout.borders.Bottom.Style == "" || layout.borders.Bottom.Style == docx.BorderNone {
		return
	}
	borderY := r.y + lineHeight
	if layout.borders.Bottom.Size > 0 {
		r.pdf.SetLineWidth(math.Max(0.5, float64(layout.borders.Bottom.Size)/8.0))
	} else {
		r.pdf.SetLineWidth(0.8)
	}
	if colorValue, ok := r.resolveColorSpec(layout.borders.Bottom.Color); ok {
		r.pdf.SetDrawColor(pdfgen.RGB(colorValue.R, colorValue.G, colorValue.B))
	} else {
		r.pdf.SetDrawColor(pdfgen.RGB(0, 0, 0))
	}
	r.pdf.Line(x+layout.indentLeft, borderY, x+width-layout.indentRight, borderY)
}

func docxImageSizePoints(img *docx.Image) (float64, float64) {
	if img == nil {
		return 0, 0
	}
	widthPt := float64(img.Width) / 12700.0
	heightPt := float64(img.Height) / 12700.0
	if widthPt <= 0 || heightPt <= 0 {
		pw, ph := img.PixelWidth, img.PixelHeight
		if pw <= 0 || ph <= 0 {
			pw, ph = 100, 75
		}
		widthPt = float64(pw) * 0.75
		heightPt = float64(ph) * 0.75
	}
	return widthPt, heightPt
}

func (r *docxPDFRenderer) drawInlineImage(img *docx.Image, x, y, lineHeight float64, allowPageBreak bool) error {
	if img == nil || len(img.Data) == 0 {
		return nil
	}
	widthPt, heightPt := docxImageSizePoints(img)
	maxWidth := r.contentWidth - (x - r.contentX)
	if maxWidth < 18 {
		maxWidth = 18
	}
	if widthPt > maxWidth {
		heightPt *= maxWidth / widthPt
		widthPt = maxWidth
	}
	if allowPageBreak {
		if err := r.ensureSpace(heightPt); err != nil {
			return err
		}
		y = r.y
	}
	imageData := img.Data
	opts := pdfgen.ImageOptions{}
	switch img.Kind {
	case docx.ImagePNG:
		opts.ImageType = pdfgen.ImageTypePNG
	case docx.ImageJPEG:
		opts.ImageType = pdfgen.ImageTypeJPEG
	case docx.ImageGIF:
		opts.ImageType = pdfgen.ImageTypeGIF
	default:
		converted, err := convertImageToPNG(img.Kind, imageData)
		if err != nil {
			return nil
		}
		imageData = converted
		opts.ImageType = pdfgen.ImageTypePNG
	}
	r.nextImageID++
	name := fmt.Sprintf("docx-image-%d", r.nextImageID)
	if err := r.pdf.RegisterImageBytes(name, imageData, opts); err != nil {
		// Fall back to PNG decoding for unsupported payloads.
		converted, convErr := convertImageToPNG(img.Kind, imageData)
		if convErr != nil {
			return nil
		}
		if err := r.pdf.RegisterImageBytes(name, converted, pdfgen.ImageOptions{ImageType: pdfgen.ImageTypePNG}); err != nil {
			return nil
		}
	}
	if err := r.pdf.ImageOptions(name, x, y, widthPt, heightPt, false, opts); err != nil {
		return err
	}
	if allowPageBreak {
		r.y += heightPt
	}
	return nil
}

func convertImageToPNG(kind docx.ImageKind, data []byte) ([]byte, error) {
	if kind == docx.ImageSVG {
		out, err := vips.Transform(data, vips.Options{Type: vips.FormatPNG})
		if err == nil && len(out) > 0 {
			return out, nil
		}
		// Fall through to a simple raster placeholder rectangle if no SVG
		// loader is available (for example librsvg missing).
		placeholder := image.NewRGBA(image.Rect(0, 0, 120, 60))
		for y := 0; y < 60; y++ {
			for x := 0; x < 120; x++ {
				placeholder.SetRGBA(x, y, color.RGBA{R: 235, G: 235, B: 240, A: 255})
			}
		}
		var buf bytes.Buffer
		if encErr := png.Encode(&buf, placeholder); encErr == nil {
			return buf.Bytes(), nil
		}
		if err != nil {
			return nil, err
		}
	}
	var img image.Image
	var err error
	switch kind {
	case docx.ImageWebP:
		img, err = webp.Decode(bytes.NewReader(data))
	case docx.ImageBMP:
		img, err = bmp.Decode(bytes.NewReader(data))
	case docx.ImageTIFF:
		img, _, err = image.Decode(bytes.NewReader(data))
	default:
		img, _, err = image.Decode(bytes.NewReader(data))
	}
	if err != nil {
		return nil, err
	}
	var out bytes.Buffer
	if err := png.Encode(&out, img); err != nil {
		return nil, err
	}
	return out.Bytes(), nil
}

func (r *docxPDFRenderer) renderTable(table *docx.Table) error {
	if table == nil || len(table.Rows) == 0 {
		return nil
	}
	widths := r.tableColumnWidths(table)
	if len(widths) == 0 {
		return nil
	}
	totalWidth := 0.0
	for _, w := range widths {
		totalWidth += w
	}
	padding := 5.0
	active := map[int]docxTableMergeState{}
	for rowIndex, row := range table.Rows {
		if err := r.ctx.Err(); err != nil {
			return err
		}
		// Build physical cell placements with grid spans and continuation cells.
		type placement struct {
			cell   *docx.TableCell
			column int
			span   int
		}
		var placements []placement
		byColumn := map[int]*docx.TableCell{}
		column := 0
		for ci := range row.Cells {
			cell := &row.Cells[ci]
			span := cell.Properties.GridSpan
			if span < 1 {
				span = 1
			}
			if cell.Properties.VerticalMerge == docx.VMergeContinue {
				// Continuation cells are represented by the restart cell's
				// rowspan; skip them instead of placing new content.
				column += span
				continue
			}
			for column < len(widths) {
				if _, exists := active[column]; exists {
					column++
					continue
				}
				break
			}
			if column >= len(widths) {
				break
			}
			if column+span > len(widths) {
				span = len(widths) - column
			}
			placements = append(placements, placement{cell: cell, column: column, span: span})
			byColumn[column] = cell
			column += span
		}
		// Compute row height.
		rowHeight := 0.0
		for _, p := range placements {
			cellWidth := 0.0
			for c := p.column; c < p.column+p.span && c < len(widths); c++ {
				cellWidth += widths[c]
			}
			h, err := r.measureCell(p.cell, cellWidth-2*padding)
			if err != nil {
				return err
			}
			if h > rowHeight {
				rowHeight = h
			}
		}
		if row.Properties.HasHeight || row.Properties.Height != 0 {
			h := twipsToPoints(row.Properties.Height)
			if row.Properties.HeightRule == "exact" || h > rowHeight {
				rowHeight = h
			}
		}
		rowHeight += 2 * padding
		if rowHeight < 12 {
			rowHeight = 12
		}
		if err := r.ensureSpace(rowHeight + 2); err != nil {
			return err
		}
		rowY := r.y
		// Draw cells.
		for col := 0; col < len(widths); {
			cell := byColumn[col]
			span := 1
			if cell != nil {
				span = cell.Properties.GridSpan
				if span < 1 {
					span = 1
				}
				if col+span > len(widths) {
					span = len(widths) - col
				}
			} else if st, ok := active[col]; ok {
				span = st.span
			}
			if span < 1 {
				span = 1
			}
			cellX := r.contentX + sumWidths(widths, 0, col)
			cellWidth := sumWidths(widths, col, span)
			if cell != nil {
				// Cell shading.
				if cell.Properties.Shading != nil {
					if fill, ok := r.resolveColorSpec(cell.Properties.Shading.Fill); ok {
						r.pdf.SetFillColor(pdfgen.RGB(fill.R, fill.G, fill.B))
						r.pdf.Rect(cellX, rowY, cellWidth, rowHeight, pdfgen.PaintFill)
					}
				}
				// Render cell blocks clipped to row height by manual cursor.
				savedY := r.y
				r.y = rowY + padding
				oldX, oldWidth := r.contentX, r.contentWidth
				r.contentX = cellX + padding
				r.contentWidth = cellWidth - 2*padding
				for _, block := range cell.Blocks {
					switch b := block.(type) {
					case *docx.Paragraph:
						if b != nil {
							if err := r.renderParagraph(b, r.contentX, r.contentWidth, false); err != nil {
								return err
							}
						}
					case *docx.Table:
						if b != nil {
							// Nested tables are rendered as a compact block.
							if err := r.renderTable(b); err != nil {
								return err
							}
						}
					}
				}
				r.y = savedY
				r.contentX, r.contentWidth = oldX, oldWidth
			}
			// Borders.
			if r.cellDrawsBorders(table, cell) {
				r.pdf.SetDrawColor(pdfgen.RGB(0, 0, 0))
				r.pdf.SetLineWidth(0.5)
				r.pdf.Rect(cellX, rowY, cellWidth, rowHeight, pdfgen.PaintStroke)
			}
			col += span
		}
		r.y += rowHeight
		// Update active vertical merges.
		nextActive := map[int]docxTableMergeState{}
		for _, p := range placements {
			if p.cell.Properties.VerticalMerge == docx.VMergeRestart {
				nextActive[p.column] = docxTableMergeState{span: p.span}
			}
		}
		active = nextActive
		_ = rowIndex
	}
	r.y += 4
	return nil
}

type docxTableMergeState struct{ span int }

func (r *docxPDFRenderer) cellDrawsBorders(table *docx.Table, cell *docx.TableCell) bool {
	if cell != nil && cell.Properties.Borders != nil {
		return true
	}
	if table.Properties.Borders != nil {
		return true
	}
	if strings.EqualFold(table.Properties.StyleID, "TableGrid") {
		return true
	}
	return false
}

func (r *docxPDFRenderer) tableColumnWidths(table *docx.Table) []float64 {
	count := len(table.Grid)
	if count == 0 {
		for _, row := range table.Rows {
			cols := 0
			for _, cell := range row.Cells {
				span := cell.Properties.GridSpan
				if span < 1 {
					span = 1
				}
				cols += span
			}
			if cols > count {
				count = cols
			}
		}
	}
	if count == 0 {
		return nil
	}
	widths := make([]float64, count)
	sum := 0.0
	if len(table.Grid) == count {
		for i, tw := range table.Grid {
			widths[i] = twipsToPoints(tw)
			sum += widths[i]
		}
	}

	// Word stores the preferred table width separately from the grid column
	// widths. A 100% table (for example a one-cell callout box) can carry a
	// small default grid width, so scale the grid to the requested width.
	target := 0.0
	if table.Properties.HasWidth {
		switch table.Properties.Width.Type {
		case docx.WidthPct:
			if percent := table.Properties.Width.Percent.Float(); percent > 0 {
				target = r.contentWidth * percent / 100
			}
		case docx.WidthDxa:
			if twips := table.Properties.Width.Twips; twips > 0 {
				target = twipsToPoints(twips)
			}
		}
		if target <= 0 && table.Properties.Width.Value50th > 0 {
			target = r.contentWidth * float64(table.Properties.Width.Value50th) / 5000
		}
	}
	if target > 0 {
		if sum <= 0 {
			for i := range widths {
				widths[i] = target / float64(count)
			}
			return widths
		}
		scale := target / sum
		for i := range widths {
			widths[i] *= scale
		}
		return widths
	}
	if sum <= 0 {
		for i := range widths {
			widths[i] = r.contentWidth / float64(count)
		}
		return widths
	}
	if sum > r.contentWidth+0.01 {
		scale := r.contentWidth / sum
		for i := range widths {
			widths[i] *= scale
		}
	}
	return widths
}

func sumWidths(widths []float64, start, count int) float64 {
	total := 0.0
	for i := start; i < start+count && i < len(widths); i++ {
		total += widths[i]
	}
	return total
}

func (r *docxPDFRenderer) measureCell(cell *docx.TableCell, width float64) (float64, error) {
	if cell == nil {
		return 0, nil
	}
	total := 0.0
	for _, block := range cell.Blocks {
		switch b := block.(type) {
		case *docx.Paragraph:
			if b == nil {
				continue
			}
			// Measure against the cell's usable width, not the page width;
			// otherwise wrapped cell text overflows the computed row height.
			savedWidth := r.contentWidth
			r.contentWidth = width
			layout, err := r.layoutParagraph(b)
			r.contentWidth = savedWidth
			if err != nil {
				return 0, err
			}
			total += layout.spacingBefore + layout.height + layout.spacingAfter
		case *docx.Table:
			if b == nil {
				continue
			}
			total += 12 * float64(len(b.Rows))
		}
	}
	return total, nil
}

func (r *docxPDFRenderer) drawHeaderFooter(section *docx.Section, pageNumber int, header bool) error {
	if section == nil {
		return nil
	}
	savedContentX, savedContentWidth := r.contentX, r.contentWidth
	r.contentX, r.contentWidth = r.pageBodyX, r.pageBodyWidth
	defer func() { r.contentX, r.contentWidth = savedContentX, savedContentWidth }()
	var hf *docx.HeaderFooter
	if header {
		hf = section.HeaderDefault
		if section.TitlePage && r.currentPage == r.sectionStartPage && section.HeaderFirst != nil {
			hf = section.HeaderFirst
		} else if r.doc.Model().Settings.EvenAndOddHeaders && r.currentPage%2 == 0 && section.HeaderEven != nil {
			hf = section.HeaderEven
		}
	} else {
		hf = section.FooterDefault
		if section.TitlePage && r.currentPage == r.sectionStartPage && section.FooterFirst != nil {
			hf = section.FooterFirst
		} else if r.doc.Model().Settings.EvenAndOddHeaders && r.currentPage%2 == 0 && section.FooterEven != nil {
			hf = section.FooterEven
		}
	}
	if hf == nil || len(hf.Blocks) == 0 {
		return nil
	}
	margins := sectionMargins(section)
	if header {
		r.y = twipsToPoints(margins.Header)
		if r.y <= 0 {
			r.y = r.marginTop / 2
		}
	} else {
		// Measure footer height so it sits above the bottom edge.
		height := 0.0
		for _, block := range hf.Blocks {
			if p, ok := block.(*docx.Paragraph); ok && p != nil {
				layout, err := r.layoutParagraph(p)
				if err != nil {
					return err
				}
				height += layout.height + layout.spacingBefore + layout.spacingAfter
			}
		}
		footerMargin := twipsToPoints(margins.Footer)
		if footerMargin <= 0 {
			footerMargin = 18
		}
		r.y = r.pageHeight - footerMargin - height
		if r.y < r.contentTop {
			r.y = r.contentTop
		}
	}
	limit := r.contentBottom
	if header {
		limit = r.contentBottom
	}
	for _, block := range hf.Blocks {
		switch b := block.(type) {
		case *docx.Paragraph:
			if b == nil {
				continue
			}
			// Render header/footer paragraph using the normal flow but page
			// breaks inside headers are ignored.
			if err := r.renderHeaderFooterParagraph(b, pageNumber); err != nil {
				return err
			}
		case *docx.Table:
			if b == nil {
				continue
			}
			// Tables in headers/footers are rendered in a simple compact form.
			if err := r.renderTable(b); err != nil {
				return err
			}
		}
		if r.y > limit && header {
			break
		}
	}
	return nil
}

func (r *docxPDFRenderer) renderHeaderFooterParagraph(p *docx.Paragraph, pageNumber int) error {
	// Resolve fields using the current page number and total placeholder.
	copyP := *p
	copyP.Content = resolveHeaderFooterContent(p.Content, r, pageNumber)
	return r.renderParagraph(&copyP, r.contentX, r.contentWidth, false)
}

func resolveHeaderFooterContent(inlines []docx.Inline, r *docxPDFRenderer, pageNumber int) []docx.Inline {
	out := make([]docx.Inline, 0, len(inlines))
	for _, inline := range inlines {
		switch item := inline.(type) {
		case *docx.Field:
			if item == nil {
				continue
			}
			text, _ := r.fieldText(item, pageNumber, true)
			if text != "" {
				out = append(out, &docx.Run{Content: []docx.RunContent{docx.Text{Value: text}}})
			}
		case *docx.Hyperlink:
			if item == nil {
				continue
			}
			childCopy := *item
			childCopy.Content = resolveHeaderFooterContent(item.Content, r, pageNumber)
			out = append(out, &childCopy)
		default:
			out = append(out, inline)
		}
	}
	return out
}

func (r *docxPDFRenderer) renderNotes() error {
	if len(r.endnoteOrder) == 0 {
		return nil
	}
	notesByID := make(map[int][]docx.Block)
	for _, note := range r.doc.Model().Endnotes {
		notesByID[note.ID] = note.Content
	}
	if r.currentSection == nil {
		if err := r.startSection(r.doc.Section(0), true); err != nil {
			return err
		}
	}
	if err := r.newPage(); err != nil {
		return err
	}
	heading := &docx.Paragraph{StyleID: "Heading1"}
	heading.AddText("Endnotes")
	if err := r.renderParagraph(heading, r.contentX, r.contentWidth, true); err != nil {
		return err
	}
	for index, id := range r.endnoteOrder {
		for _, p := range noteParagraphs(notesByID[id], index+1) {
			if err := r.renderParagraph(p, r.contentX, r.contentWidth, true); err != nil {
				return err
			}
		}
	}
	return r.flushPageFootnotes()
}

func (r *docxPDFRenderer) newFootnoteIDs(atoms []docxAtom) []int {
	var ids []int
	for _, atom := range atoms {
		if atom.kind != atomFootnote || r.footnoteQueued[atom.footnoteID] {
			continue
		}
		duplicate := false
		for _, existing := range ids {
			if existing == atom.footnoteID {
				duplicate = true
				break
			}
		}
		if !duplicate {
			ids = append(ids, atom.footnoteID)
		}
	}
	return ids
}

func (r *docxPDFRenderer) queueFootnotes(ids []int, height float64) {
	if len(ids) == 0 {
		return
	}
	for _, id := range ids {
		if r.footnoteQueued[id] {
			continue
		}
		r.footnoteQueued[id] = true
		r.pageFootnotes = append(r.pageFootnotes, id)
	}
	r.pageFootnoteHeight += height
}

func (r *docxPDFRenderer) measureFootnoteIDs(ids []int) float64 {
	if len(ids) == 0 {
		return 0
	}
	total := 0.0
	if len(r.pageFootnotes) == 0 {
		total += 8
	}
	for _, id := range ids {
		for _, p := range r.footnoteParagraphs(id) {
			layout, err := r.layoutParagraph(p)
			if err == nil {
				total += layout.spacingBefore + layout.height + layout.spacingAfter + 2
			}
		}
	}
	return total
}

func (r *docxPDFRenderer) footnoteParagraphs(id int) []*docx.Paragraph {
	number := 1
	for idx, existing := range r.footnoteOrder {
		if existing == id {
			number = idx + 1
			break
		}
	}
	var blocks []docx.Block
	for _, note := range r.doc.Model().Footnotes {
		if note.ID == id {
			blocks = note.Content
			break
		}
	}
	return noteParagraphs(blocks, number)
}

func noteParagraphs(blocks []docx.Block, number int) []*docx.Paragraph {
	var paras []*docx.Paragraph
	for _, block := range blocks {
		if p, ok := block.(*docx.Paragraph); ok && p != nil {
			copyP := *p
			copyP.Content = append([]docx.Inline(nil), p.Content...)
			paras = append(paras, &copyP)
		}
	}
	if len(paras) == 0 {
		paras = []*docx.Paragraph{{}}
	}
	prefix := fmt.Sprintf("%d. ", number)
	paras[0].Content = append([]docx.Inline{
		&docx.Run{Content: []docx.RunContent{docx.Text{Value: prefix}}},
	}, paras[0].Content...)
	return paras
}

func (r *docxPDFRenderer) flushPageFootnotes() error {
	if len(r.pageFootnotes) == 0 {
		return nil
	}
	height := r.pageFootnoteHeight
	top := r.contentBottom - height
	if top < r.contentTop {
		top = r.contentTop
	}
	saveX, saveWidth, saveY := r.contentX, r.contentWidth, r.y
	saveInNote := r.inFootnoteRender
	r.contentX, r.contentWidth = r.pageBodyX, r.pageBodyWidth
	r.inFootnoteRender = true
	r.y = top + 8
	r.pdf.SetDrawColor(pdfgen.RGB(128, 128, 128))
	r.pdf.SetLineWidth(0.5)
	sepWidth := r.contentWidth
	if sepWidth > 120 {
		sepWidth = 120
	}
	r.pdf.Line(r.contentX, top+2, r.contentX+sepWidth, top+2)
	notes := append([]int(nil), r.pageFootnotes...)
	r.pageFootnotes = nil
	r.pageFootnoteHeight = 0
	for _, id := range notes {
		for _, p := range r.footnoteParagraphs(id) {
			if err := r.renderParagraph(p, r.contentX, r.contentWidth, false); err != nil {
				r.inFootnoteRender = saveInNote
				r.contentX, r.contentWidth, r.y = saveX, saveWidth, saveY
				return err
			}
		}
	}
	r.inFootnoteRender = saveInNote
	r.contentX, r.contentWidth, r.y = saveX, saveWidth, saveY
	return nil
}
