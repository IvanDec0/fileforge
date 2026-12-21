package engine

import (
	"bytes"
	"context"
	"errors"
	"image"
	"image/color"
	"image/png"
	"math"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/IvanDec0/go-pdfgen/pdfgen"
)

func TestResolvePageSetupDefaults(t *testing.T) {
	setup, err := resolvePageSetup(RenderConfig{})
	if err != nil {
		t.Fatalf("expected default page setup to resolve, got %v", err)
	}

	if setup.PageSize != "A4" || setup.Orientation != "P" {
		t.Fatalf("expected A4 portrait, got %s/%s", setup.PageSize, setup.Orientation)
	}
	if setup.PageWidthMM != 210 || setup.PageHeightMM != 297 {
		t.Fatalf("expected A4 dimensions, got %.1fx%.1f", setup.PageWidthMM, setup.PageHeightMM)
	}
	if setup.MarginTopMM != 20 || setup.MarginRightMM != 15 || setup.MarginBottomMM != 18 || setup.MarginLeftMM != 15 {
		t.Fatalf("unexpected default margins: %+v", setup)
	}
}

func TestResolvePageSetupKeepsExplicitZeroMargin(t *testing.T) {
	setup, err := resolvePageSetup(RenderConfig{MarginTopMM: 0, MarginRightMM: 10, MarginBottomMM: 10, MarginLeftMM: 10})
	if err != nil {
		t.Fatalf("expected page setup to resolve, got %v", err)
	}
	if setup.MarginTopMM != 0 {
		t.Fatalf("expected explicit zero top margin to be kept, got %.2f", setup.MarginTopMM)
	}
}

func TestResolvePageSetupLetterLandscape(t *testing.T) {
	setup, err := resolvePageSetup(RenderConfig{PageSize: "letter", Orientation: "l"})
	if err != nil {
		t.Fatalf("expected page setup to resolve, got %v", err)
	}

	if setup.PageSize != "Letter" {
		t.Fatalf("expected normalized Letter, got %q", setup.PageSize)
	}
	if setup.Orientation != "L" {
		t.Fatalf("expected normalized L, got %q", setup.Orientation)
	}
	if setup.PageWidthMM != 279.4 || setup.PageHeightMM != 215.9 {
		t.Fatalf("expected swapped Letter dimensions, got %.1fx%.1f", setup.PageWidthMM, setup.PageHeightMM)
	}
}

func TestResolvePageSetupRejectsInvalidValues(t *testing.T) {
	cases := []struct {
		name string
		cfg  RenderConfig
	}{
		{name: "page size", cfg: RenderConfig{PageSize: "A5"}},
		{name: "orientation", cfg: RenderConfig{Orientation: "diagonal"}},
		{name: "negative margin", cfg: RenderConfig{MarginLeftMM: -1}},
		{name: "non finite margin", cfg: RenderConfig{MarginBottomMM: math.NaN()}},
		{name: "margins exceed page width", cfg: RenderConfig{MarginLeftMM: 150, MarginRightMM: 150}},
		{name: "margins exceed page height", cfg: RenderConfig{MarginTopMM: 200, MarginBottomMM: 200}},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if _, err := resolvePageSetup(tc.cfg); err == nil {
				t.Fatal("expected an error")
			}
		})
	}
}

func TestRenderMarkdownToPDFLeavesOnlyPublishedFile(t *testing.T) {
	dir := t.TempDir()
	inputPath := filepath.Join(dir, "document.md")
	if err := os.WriteFile(inputPath, []byte("# Title\n\nBody.\n"), 0o644); err != nil {
		t.Fatalf("write markdown fixture: %v", err)
	}

	outDir := filepath.Join(dir, "out")
	if err := os.MkdirAll(outDir, 0o755); err != nil {
		t.Fatalf("mkdir output dir: %v", err)
	}
	outputPath := filepath.Join(outDir, "document.pdf")

	if err := RenderMarkdownToPDF(context.Background(), RenderConfig{InputPath: inputPath, OutputPath: outputPath}); err != nil {
		t.Fatalf("expected render to succeed, got %v", err)
	}
	if _, err := os.Stat(outputPath); err != nil {
		t.Fatalf("expected published output: %v", err)
	}
	published, err := os.ReadFile(outputPath)
	if err != nil {
		t.Fatalf("read published output: %v", err)
	}
	for _, want := range []string{
		"/ViewerPreferences << /FitWindow true /DisplayDocTitle true >>",
		"/Generator (FileForge)",
	} {
		if !strings.Contains(string(published), want) {
			t.Errorf("published PDF is missing %q", want)
		}
	}

	entries, err := os.ReadDir(outDir)
	if err != nil {
		t.Fatalf("read output dir: %v", err)
	}
	if len(entries) != 1 || entries[0].Name() != "document.pdf" {
		t.Fatalf("expected only the published file, got %v", entryNames(entries))
	}
}

func TestRenderMarkdownToPDFRemovesTempWhenPublishFails(t *testing.T) {
	dir := t.TempDir()
	inputPath := filepath.Join(dir, "document.md")
	if err := os.WriteFile(inputPath, []byte("# Title\n"), 0o644); err != nil {
		t.Fatalf("write markdown fixture: %v", err)
	}

	outDir := filepath.Join(dir, "out")
	if err := os.MkdirAll(outDir, 0o755); err != nil {
		t.Fatalf("mkdir output dir: %v", err)
	}

	// A directory in the destination position makes publication fail after the
	// PDF was already written to the sibling temp file.
	outputPath := filepath.Join(outDir, "document.pdf")
	if err := os.Mkdir(outputPath, 0o755); err != nil {
		t.Fatalf("create blocking directory: %v", err)
	}

	if err := RenderMarkdownToPDF(context.Background(), RenderConfig{InputPath: inputPath, OutputPath: outputPath}); err == nil {
		t.Fatal("expected publication to fail")
	}

	entries, err := os.ReadDir(outDir)
	if err != nil {
		t.Fatalf("read output dir: %v", err)
	}
	if len(entries) != 1 || entries[0].Name() != "document.pdf" {
		t.Fatalf("expected the temp file to be removed, got %v", entryNames(entries))
	}
}

func setupMarkdownImageCase(t *testing.T, markdown string) (inputPath, outputPath, docDir string) {
	t.Helper()
	dir := t.TempDir()
	docDir = filepath.Join(dir, "doc")
	if err := os.MkdirAll(docDir, 0o755); err != nil {
		t.Fatalf("mkdir document dir: %v", err)
	}
	outDir := filepath.Join(dir, "out")
	if err := os.MkdirAll(outDir, 0o755); err != nil {
		t.Fatalf("mkdir output dir: %v", err)
	}
	inputPath = filepath.Join(docDir, "document.md")
	if err := os.WriteFile(inputPath, []byte(markdown), 0o644); err != nil {
		t.Fatalf("write markdown fixture: %v", err)
	}
	outputPath = filepath.Join(outDir, "document.pdf")
	return inputPath, outputPath, docDir
}

func writeTestPNG(t *testing.T, path string) {
	t.Helper()
	img := image.NewRGBA(image.Rect(0, 0, 2, 2))
	img.Set(0, 0, color.RGBA{R: 0x2f, G: 0x6f, B: 0xed, A: 0xff})
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		t.Fatalf("encode png fixture: %v", err)
	}
	if err := os.WriteFile(path, buf.Bytes(), 0o644); err != nil {
		t.Fatalf("write png fixture: %v", err)
	}
}

func requireRenderRejectedWithoutOutput(t *testing.T, inputPath, outputPath string) {
	t.Helper()
	if err := RenderMarkdownToPDF(context.Background(), RenderConfig{InputPath: inputPath, OutputPath: outputPath}); err == nil {
		t.Fatal("expected render to fail")
	}
	if _, err := os.Stat(outputPath); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("expected no output pdf, stat error = %v", err)
	}
	entries, err := os.ReadDir(filepath.Dir(outputPath))
	if err != nil {
		t.Fatalf("read output dir: %v", err)
	}
	if len(entries) != 0 {
		t.Fatalf("expected no files in output dir, got %v", entryNames(entries))
	}
}

func TestRenderMarkdownToPDFRendersLocalImageInsideDocumentFolder(t *testing.T) {
	inputPath, outputPath, docDir := setupMarkdownImageCase(t, "![image](image.png)\n")
	writeTestPNG(t, filepath.Join(docDir, "image.png"))

	if err := RenderMarkdownToPDF(context.Background(), RenderConfig{InputPath: inputPath, OutputPath: outputPath}); err != nil {
		t.Fatalf("expected render to succeed, got %v", err)
	}
	info, err := os.Stat(outputPath)
	if err != nil {
		t.Fatalf("expected published output: %v", err)
	}
	if info.Size() == 0 {
		t.Fatal("expected non-empty output pdf")
	}
}

func TestRenderMarkdownToPDFRejectsParentTraversalImage(t *testing.T) {
	inputPath, outputPath, docDir := setupMarkdownImageCase(t, "![outside](../outside.png)\n")
	writeTestPNG(t, filepath.Join(filepath.Dir(docDir), "outside.png"))

	requireRenderRejectedWithoutOutput(t, inputPath, outputPath)
}

func TestRenderMarkdownToPDFRejectsAbsoluteImagePath(t *testing.T) {
	outsideDir := t.TempDir()
	outsidePath := filepath.Join(outsideDir, "outside.png")
	writeTestPNG(t, outsidePath)

	markdown := "<img src=\"" + filepath.ToSlash(outsidePath) + "\">\n"
	inputPath, outputPath, _ := setupMarkdownImageCase(t, markdown)

	requireRenderRejectedWithoutOutput(t, inputPath, outputPath)
}

func TestRenderMarkdownToPDFRejectsSymlinkOutsideDocumentFolder(t *testing.T) {
	inputPath, outputPath, docDir := setupMarkdownImageCase(t, "![link](link.png)\n")
	outsidePath := filepath.Join(filepath.Dir(docDir), "outside.png")
	writeTestPNG(t, outsidePath)
	if err := os.Symlink(outsidePath, filepath.Join(docDir, "link.png")); err != nil {
		t.Skipf("symlinks are not available: %v", err)
	}

	requireRenderRejectedWithoutOutput(t, inputPath, outputPath)
}

func TestRenderMarkdownToPDFRejectsOversizedLocalImage(t *testing.T) {
	inputPath, outputPath, docDir := setupMarkdownImageCase(t, "![large](large.png)\n")
	file, err := os.Create(filepath.Join(docDir, "large.png"))
	if err != nil {
		t.Fatalf("create large image fixture: %v", err)
	}
	if err := file.Truncate(int64(maxLocalImageBytes) + 1); err != nil {
		_ = file.Close()
		t.Fatalf("truncate large image fixture: %v", err)
	}
	if err := file.Close(); err != nil {
		t.Fatalf("close large image fixture: %v", err)
	}

	requireRenderRejectedWithoutOutput(t, inputPath, outputPath)
}

func TestDrawHTMLApproxSurfacesPdfgenStickyError(t *testing.T) {
	pdf, err := pdfgen.New(
		pdfgen.WithUnit(pdfgen.UnitMillimeter),
		pdfgen.WithPageFormat(pdfgen.PageA4),
	)
	if err != nil {
		t.Fatalf("create pdf: %v", err)
	}
	// A right margin wider than the page makes the void MultiCell call fail.
	// pdfgen records that failure as a sticky error, which drawHTMLApprox must
	// surface at its boundary instead of returning nil.
	pdf.SetMargins(0, 0, 500)
	if err := pdf.AddPage(); err != nil {
		t.Fatalf("add page: %v", err)
	}
	if err := pdf.SetFont("Helvetica", "", defaultBodyFontSize); err != nil {
		t.Fatalf("set font: %v", err)
	}

	layout := renderPlan{PageWidth: 210, TopMargin: 20, BottomMargin: 18, LeftMargin: 15, RightMargin: 15}
	if err := drawHTMLApprox(context.Background(), pdf, "<p>Body</p>\n", t.TempDir(), layout); err == nil {
		t.Fatal("expected drawHTMLApprox to surface the sticky pdfgen error")
	}
	if err := pdf.Err(); err == nil {
		t.Fatal("expected pdfgen to keep its sticky error")
	}
}

func entryNames(entries []os.DirEntry) []string {
	names := make([]string, 0, len(entries))
	for _, entry := range entries {
		names = append(names, entry.Name())
	}

	return names
}

func TestDrawHTMLApproxRendersMarkdownTableWithPDFGen(t *testing.T) {
	htmlSource, err := markdownToHTML([]byte("| Product | Qty |\n| --- | --- |\n| Apples | 3 |\n| Pears | 5 |\n"))
	if err != nil {
		t.Fatalf("markdown render: %v", err)
	}
	pdf, err := pdfgen.New(
		pdfgen.WithUnit(pdfgen.UnitMillimeter),
		pdfgen.WithPageFormat(pdfgen.PageA4),
		pdfgen.WithCompression(false),
	)
	if err != nil {
		t.Fatalf("create pdf: %v", err)
	}
	if err := pdf.AddPage(); err != nil {
		t.Fatalf("add page: %v", err)
	}
	if err := pdf.SetFont("Helvetica", "", defaultBodyFontSize); err != nil {
		t.Fatalf("set font: %v", err)
	}
	layout := renderPlan{PageWidth: 210, TopMargin: 20, BottomMargin: 18, LeftMargin: 15, RightMargin: 15}
	if err := drawHTMLApprox(context.Background(), pdf, htmlSource, t.TempDir(), layout); err != nil {
		t.Fatalf("drawHTMLApprox: %v", err)
	}
	if err := pdf.Err(); err != nil {
		t.Fatalf("pdf error: %v", err)
	}
	data, err := pdf.Bytes()
	if err != nil {
		t.Fatalf("pdf bytes: %v", err)
	}
	raw := string(data)
	for _, want := range []string{"(Product)", "(Qty)", "(Apples)", "(Pears)", " re S", " re f"} {
		if !strings.Contains(raw, want) {
			t.Errorf("rendered table PDF is missing %q", want)
		}
	}
}
