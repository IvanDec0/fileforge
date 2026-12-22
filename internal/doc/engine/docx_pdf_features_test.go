package engine

import (
	"bytes"
	"context"
	"image/png"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"testing"

	docx "github.com/IvanDec0/go-docx/docx"
	"github.com/IvanDec0/go-vips/vips"
)

func renderDOCXDocumentFixture(t *testing.T, doc *docx.Document) (string, string) {
	t.Helper()
	data, err := doc.Bytes()
	if err != nil {
		t.Fatalf("docx bytes: %v", err)
	}
	dir := t.TempDir()
	inputPath := filepath.Join(dir, "input.docx")
	outputPath := filepath.Join(dir, "output.pdf")
	if err := os.WriteFile(inputPath, data, 0o644); err != nil {
		t.Fatalf("write docx: %v", err)
	}
	if err := renderDOCXToPDF(context.Background(), inputPath, outputPath); err != nil {
		t.Fatalf("render docx to pdf: %v", err)
	}
	return dir, outputPath
}

func pdfPageText(t *testing.T, path string, page int) string {
	t.Helper()
	requireBinary(t, "pdftotext")
	cmd := exec.Command("pdftotext", "-f", strconv.Itoa(page), "-l", strconv.Itoa(page), "-layout", path, "-")
	out, err := cmd.Output()
	if err != nil {
		t.Fatalf("pdftotext page %d: %v", page, err)
	}
	return string(out)
}

func TestDOCXRendererFootnotesStayOnTheirPage(t *testing.T) {
	note := &docx.Paragraph{Content: []docx.Inline{
		&docx.Run{Content: []docx.RunContent{docx.Text{Value: "Footnote body on page one"}}},
	}}
	doc, err := docx.New()
	if err != nil {
		t.Fatalf("docx.New: %v", err)
	}
	noteID := doc.AddFootnote(note)
	first := doc.AddParagraph("")
	first.AddText("Body text with a footnote")
	first.AddRun(&docx.Run{Content: []docx.RunContent{docx.FootnoteReference{ID: noteID}}})

	breakParagraph := doc.AddParagraph("")
	breakParagraph.AddRun(&docx.Run{Content: []docx.RunContent{docx.Break{Type: docx.BreakPage}}})

	second := doc.AddParagraph("")
	second.AddText("Second page body")

	_, path := renderDOCXDocumentFixture(t, doc)
	if pages := pdfPageCount(t, path); pages != 2 {
		t.Fatalf("page count = %d, want 2", pages)
	}
	pageOne := pdfPageText(t, path, 1)
	pageTwo := pdfPageText(t, path, 2)
	if !strings.Contains(pageOne, "Footnote body on page one") {
		t.Errorf("page 1 missing footnote text:\n%s", pageOne)
	}
	if strings.Contains(pageTwo, "Footnote body on page one") {
		t.Errorf("page 2 should not repeat the footnote:\n%s", pageTwo)
	}
	if !strings.Contains(pageTwo, "Second page body") {
		t.Errorf("page 2 missing body text:\n%s", pageTwo)
	}
}

func TestDOCXRendererColumnBreakMovesToRightColumn(t *testing.T) {
	requireBinary(t, "pdftotext")
	doc, err := docx.New()
	if err != nil {
		t.Fatalf("docx.New: %v", err)
	}
	sec := doc.DefaultSection()
	sec.Columns = docx.SectionColumns{Count: 2, Equal: true, Space: docx.Points(18)}

	left := doc.AddParagraph("")
	left.AddText("Left column marker")
	breaker := doc.AddParagraph("")
	breaker.AddRun(&docx.Run{Content: []docx.RunContent{docx.Break{Type: docx.BreakColumn}}})
	right := doc.AddParagraph("")
	right.AddText("Right column marker")

	_, path := renderDOCXDocumentFixture(t, doc)
	cmd := exec.Command("pdftotext", "-bbox", "-f", "1", "-l", "1", path, "-")
	out, err := cmd.Output()
	if err != nil {
		t.Fatalf("pdftotext -bbox: %v", err)
	}
	type wordBox struct {
		x, y float64
		text string
	}
	wordRE := regexp.MustCompile(`<word xMin="([^"]+)" yMin="([^"]+)"[^>]*>([^<]*)</word>`)
	var words []wordBox
	for _, match := range wordRE.FindAllStringSubmatch(string(out), -1) {
		x, err := strconv.ParseFloat(match[1], 64)
		if err != nil {
			t.Fatalf("parse word x: %v", err)
		}
		y, err := strconv.ParseFloat(match[2], 64)
		if err != nil {
			t.Fatalf("parse word y: %v", err)
		}
		words = append(words, wordBox{x: x, y: y, text: match[3]})
	}
	var leftBox, rightBox *wordBox
	for i := range words {
		switch {
		case strings.Contains(words[i].text, "Left") && leftBox == nil:
			leftBox = &words[i]
		case strings.Contains(words[i].text, "Right") && rightBox == nil:
			rightBox = &words[i]
		}
	}
	if leftBox == nil || rightBox == nil {
		t.Fatalf("missing column words in bbox output:\n%s", out)
	}
	if rightBox.x <= leftBox.x+100 {
		t.Errorf("right column x = %.1f, left column x = %.1f; want separated columns", rightBox.x, leftBox.x)
	}
	if rightBox.y > leftBox.y+8 {
		t.Errorf("right column y = %.1f, left column y = %.1f; column break should restart at top", rightBox.y, leftBox.y)
	}
}

func TestDOCXRendererRasterizesSVG(t *testing.T) {
	svg := []byte(`<svg xmlns="http://www.w3.org/2000/svg" width="40" height="20"><rect width="40" height="20" fill="red"/></svg>`)
	if _, err := vips.Transform(svg, vips.Options{Type: vips.FormatPNG}); err != nil {
		t.Skipf("libvips SVG loader unavailable: %v", err)
	}
	out, err := convertImageToPNG(docx.ImageSVG, svg)
	if err != nil {
		t.Fatalf("convertImageToPNG(SVG): %v", err)
	}
	img, err := png.Decode(bytes.NewReader(out))
	if err != nil {
		t.Fatalf("decode rasterized SVG: %v", err)
	}
	if img.Bounds().Dx() != 40 || img.Bounds().Dy() != 20 {
		t.Fatalf("rasterized size = %dx%d, want 40x20", img.Bounds().Dx(), img.Bounds().Dy())
	}
	r, g, b, _ := img.At(20, 10).RGBA()
	if r>>8 < 180 || g>>8 > 90 || b>>8 > 90 {
		t.Fatalf("rasterized pixel = rgb(%d,%d,%d), want red", r>>8, g>>8, b>>8)
	}

	doc, err := docx.New()
	if err != nil {
		t.Fatalf("docx.New: %v", err)
	}
	imgModel, err := docx.NewImage(svg)
	if err != nil {
		t.Fatalf("NewImage(SVG): %v", err)
	}
	p := doc.AddParagraph("")
	p.AddRun(&docx.Run{Content: []docx.RunContent{imgModel}})
	_, path := renderDOCXDocumentFixture(t, doc)
	if pages := pdfPageCount(t, path); pages != 1 {
		t.Fatalf("page count = %d, want 1", pages)
	}
}

func TestDOCXRendererFallbackFontSplitsUncoveredScript(t *testing.T) {
	candidates := []string{
		"/usr/share/fonts/noto/NotoSansKhmer-Black.ttf",
		"/usr/share/fonts/noto/NotoSansArabic-Regular.ttf",
		"/usr/share/fonts/truetype/wqy/wqy-zenhei.ttc",
		"/usr/share/fonts/truetype/droid/DroidSansFallbackFull.ttf",
		"/usr/share/fonts/opentype/noto/NotoSansCJK-Regular.ttc",
	}
	var fallback string
	var probe rune
	for _, candidate := range candidates {
		if _, err := os.Stat(candidate); err != nil {
			continue
		}
		if strings.Contains(candidate, "Khmer") {
			probe = '\u1780'
		} else if strings.Contains(candidate, "Arabic") {
			probe = '\u0627'
		} else {
			probe = '\u4e2d'
		}
		fallback = candidate
		break
	}
	if fallback == "" {
		t.Skip("no broad-coverage fallback font installed")
	}
	t.Setenv("FILEFORGE_DOCX_FALLBACK_FONT", fallback)

	doc, err := docx.New()
	if err != nil {
		t.Fatalf("docx.New: %v", err)
	}
	renderer, err := newDOCXPDFRenderer(context.Background(), doc)
	if err != nil {
		t.Fatalf("new renderer: %v", err)
	}
	if renderer.fallbackFamily == "" {
		t.Fatalf("fallback font %s was not registered", fallback)
	}
	if renderer.pdf.HasGlyph("ffsans", "", probe) {
		t.Skipf("bundled font already covers %U; cannot prove fallback", probe)
	}
	if !renderer.pdf.HasGlyph(renderer.fallbackFamily, "", probe) {
		t.Skipf("fallback font %s does not cover %U", fallback, probe)
	}
	segments := renderer.coverageSegments("A"+string(probe)+"B", "ffsans", "")
	if len(segments) != 3 {
		t.Fatalf("segments = %#v, want 3", segments)
	}
	if segments[0].text != "A" || segments[1].text != string(probe) || segments[2].text != "B" {
		t.Fatalf("segment texts = %#v", segments)
	}
	if segments[0].family != "ffsans" || segments[1].family != renderer.fallbackFamily || segments[2].family != "ffsans" {
		t.Fatalf("segment families = %#v", segments)
	}
}

func TestDOCXRendererAddsOutlineBookmarksAndCatalogMetadata(t *testing.T) {
	doc, err := docx.New(docx.WithTitle("Outline test"))
	if err != nil {
		t.Fatalf("docx.New: %v", err)
	}
	doc.AddHeading(1, "Executive Summary")
	doc.AddHeading(2, "Key figures")
	doc.AddPageBreak()
	doc.AddHeading(1, "Appendix")

	_, path := renderDOCXDocumentFixture(t, doc)
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read rendered pdf: %v", err)
	}
	raw := string(data)
	for _, want := range []string{
		"/Outlines ",
		"/PageMode /UseOutlines",
		"/ViewerPreferences << /FitWindow true /DisplayDocTitle true >>",
		"/Generator (FileForge)",
		"/Title (Executive Summary)",
		"/Title (Key figures)",
		"/Title (Appendix)",
	} {
		if !strings.Contains(raw, want) {
			t.Errorf("rendered PDF is missing %q", want)
		}
	}
}
