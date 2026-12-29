package engine

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"image"
	"image/color"
	"image/png"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"testing"

	"fileforge-desktop/internal/testutil"

	"github.com/IvanDec0/go-pdfgen/pdfgen"
)

type compareFakeRunner struct {
	mu     sync.Mutex
	calls  []string
	text   func(input string, page int) (string, error)
	render func(input string, page, dpi int, prefix string) error
}

func (r *compareFakeRunner) Output(ctx context.Context, name string, args []string) ([]byte, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	r.mu.Lock()
	r.calls = append(r.calls, name+" "+strings.Join(args, " "))
	r.mu.Unlock()

	switch name {
	case "pdftotext":
		page := compareFlagInt(args, "-f")
		input := ""
		if len(args) >= 2 {
			input = args[len(args)-2]
		}
		if r.text == nil {
			return []byte(""), nil
		}
		text, err := r.text(input, page)
		if err != nil {
			return nil, err
		}
		return []byte(text), nil
	case "pdftoppm":
		page := compareFlagInt(args, "-f")
		dpi := compareFlagInt(args, "-r")
		input := ""
		prefix := ""
		if len(args) >= 2 {
			input = args[len(args)-2]
			prefix = args[len(args)-1]
		}
		if r.render == nil {
			return nil, errors.New("fake runner has no render handler")
		}
		if err := r.render(input, page, dpi, prefix); err != nil {
			return nil, err
		}
		return nil, nil
	default:
		return nil, fmt.Errorf("unexpected command %q", name)
	}
}

func (r *compareFakeRunner) callNames() []string {
	r.mu.Lock()
	defer r.mu.Unlock()

	names := make([]string, 0, len(r.calls))
	for _, call := range r.calls {
		names = append(names, strings.Fields(call)[0])
	}
	return names
}

func compareFlagInt(args []string, flag string) int {
	for index := 0; index+1 < len(args); index++ {
		if args[index] == flag {
			value, err := strconv.Atoi(args[index+1])
			if err == nil {
				return value
			}
		}
	}
	return 0
}

type compareFixtureRect struct {
	X, Y, Width, Height float64
	R, G, B             uint8
}

type compareFixturePage struct {
	Width, Height float64
	Lines         []string
	Rect          *compareFixtureRect
	TextWhite     bool
}

func writeCompareFixturePDF(t *testing.T, path string, pages []compareFixturePage) {
	t.Helper()

	width := 300.0
	height := 400.0
	if len(pages) > 0 && pages[0].Width > 0 && pages[0].Height > 0 {
		width, height = pages[0].Width, pages[0].Height
	}
	doc, err := pdfgen.New(pdfgen.WithUnit(pdfgen.UnitPoint), pdfgen.WithCustomSize(width, height))
	if err != nil {
		t.Fatalf("new fixture PDF: %v", err)
	}
	doc.SetMargins(0, 0, 0)
	doc.SetAutoPageBreak(false, 0)
	doc.SetFont("Helvetica", "", 14)

	for index, page := range pages {
		pageWidth, pageHeight := page.Width, page.Height
		if pageWidth <= 0 || pageHeight <= 0 {
			pageWidth, pageHeight = width, height
		}
		if err := doc.AddPageFormat(pdfgen.Portrait, pdfgen.Size{Width: pageWidth, Height: pageHeight}); err != nil {
			t.Fatalf("add fixture page %d: %v", index+1, err)
		}
		if page.Rect != nil {
			doc.SetFillColor(pdfgen.RGB(page.Rect.R, page.Rect.G, page.Rect.B))
			doc.Rect(page.Rect.X, page.Rect.Y, page.Rect.Width, page.Rect.Height, pdfgen.PaintFill)
		}
		textColor := pdfgen.RGB(0, 0, 0)
		if page.TextWhite {
			textColor = pdfgen.RGB(255, 255, 255)
		}
		doc.SetTextColor(textColor)
		y := pageHeight - 60
		for _, line := range page.Lines {
			doc.Text(40, y, line)
			y -= 22
		}
	}
	if err := doc.SaveFile(path); err != nil {
		t.Fatalf("save fixture PDF: %v", err)
	}
}

func compareWritePNG(t *testing.T, path string, width, height int, pixel func(x, y int) color.RGBA) {
	t.Helper()

	canvas := image.NewRGBA(image.Rect(0, 0, width, height))
	for y := 0; y < height; y++ {
		for x := 0; x < width; x++ {
			canvas.SetRGBA(x, y, pixel(x, y))
		}
	}
	var buffer bytes.Buffer
	if err := png.Encode(&buffer, canvas); err != nil {
		t.Fatalf("encode fixture PNG: %v", err)
	}
	if err := os.WriteFile(path, buffer.Bytes(), 0o644); err != nil {
		t.Fatalf("write fixture PNG: %v", err)
	}
}

func compareSolidPixel(r, g, b uint8) func(x, y int) color.RGBA {
	return func(x, y int) color.RGBA {
		return color.RGBA{R: r, G: g, B: b, A: 255}
	}
}

func compareBlockPixel(width, height int, block image.Rectangle, r, g, b uint8) func(x, y int) color.RGBA {
	return func(x, y int) color.RGBA {
		if image.Pt(x, y).In(block) {
			return color.RGBA{R: r, G: g, B: b, A: 255}
		}
		return color.RGBA{R: 255, G: 255, B: 255, A: 255}
	}
}

func compareTestPairs(t *testing.T) (string, string) {
	t.Helper()

	dir := t.TempDir()
	base := filepath.Join(dir, "base.pdf")
	revised := filepath.Join(dir, "revised.pdf")
	writeCompareFixturePDF(t, base, []compareFixturePage{{Lines: []string{"page one"}}, {Lines: []string{"page two"}}})
	writeCompareFixturePDF(t, revised, []compareFixturePage{{Lines: []string{"page one"}}, {Lines: []string{"page two"}}})
	return base, revised
}

func readCompareReport(t *testing.T, outputDir string) (CompareReport, []byte) {
	t.Helper()

	reportPath := filepath.Join(outputDir, compareReportFile)
	data, err := os.ReadFile(reportPath)
	if err != nil {
		t.Fatalf("read report: %v", err)
	}
	var report CompareReport
	if err := json.Unmarshal(data, &report); err != nil {
		t.Fatalf("parse report JSON: %v", err)
	}
	return report, data
}

func TestNormalizeCompareOptions(t *testing.T) {
	normalized, err := NormalizeCompareOptions(CompareOptions{})
	if err != nil {
		t.Fatalf("normalize zero options: %v", err)
	}
	if normalized.Mode != CompareDefaultMode || normalized.VisualDPI != CompareDefaultDPI {
		t.Fatalf("normalized defaults = %+v", normalized)
	}

	cases := []struct {
		name string
		opts CompareOptions
		code string
	}{
		{name: "mode invalid", opts: CompareOptions{Mode: "pixels"}, code: ErrorCodeCompareModeInvalid},
		{name: "dpi low", opts: CompareOptions{VisualDPI: 71}, code: ErrorCodeCompareDPIInvalid},
		{name: "dpi high", opts: CompareOptions{VisualDPI: 201}, code: ErrorCodeCompareDPIInvalid},
		{name: "threshold high", opts: CompareOptions{Threshold: 256}, code: ErrorCodeCompareThresholdInvalid},
		{name: "threshold low", opts: CompareOptions{Threshold: -1}, code: ErrorCodeCompareThresholdInvalid},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			_, got := NormalizeCompareOptions(tc.opts)
			if got == nil || got.Code != tc.code {
				t.Fatalf("error = %+v, want code %s", got, tc.code)
			}
		})
	}
}

func TestCheckCompareRuntimeMissingBinaries(t *testing.T) {
	original := compareLookPath
	t.Cleanup(func() { compareLookPath = original })

	missing := func(binary string) func(string) (string, error) {
		return func(name string) (string, error) {
			if name == binary {
				return "", errors.New("not found")
			}
			return "/bin/" + name, nil
		}
	}

	compareLookPath = missing("pdftotext")
	if err := CheckCompareRuntime(CompareModeText); err == nil || err.Code != ErrorCodeComparePDFToTextMissing {
		t.Fatalf("text runtime error = %+v, want %s", err, ErrorCodeComparePDFToTextMissing)
	}
	if err := CheckCompareRuntime(CompareModeVisual); err != nil {
		t.Fatalf("visual mode must not require pdftotext: %+v", err)
	}

	compareLookPath = missing("pdftoppm")
	if err := CheckCompareRuntime(CompareModeVisual); err == nil || err.Code != ErrorCodeComparePDFToPPMissing {
		t.Fatalf("visual runtime error = %+v, want %s", err, ErrorCodeComparePDFToPPMissing)
	}
	if err := CheckCompareRuntime(CompareModeText); err != nil {
		t.Fatalf("text mode must not require pdftoppm: %+v", err)
	}

	compareLookPath = missing("pdftoppm")
	if err := CheckCompareRuntime(CompareModeBoth); err == nil || err.Code != ErrorCodeComparePDFToPPMissing {
		t.Fatalf("both runtime error = %+v, want %s", err, ErrorCodeComparePDFToPPMissing)
	}
}

func TestBuildCompareTextDiffHunks(t *testing.T) {
	t.Run("identical", func(t *testing.T) {
		diff, warnings := buildCompareTextDiff("alpha\nbeta\n", "alpha\nbeta\n", false)
		if diff.Changed || len(diff.Hunks) != 0 || len(warnings) != 0 {
			t.Fatalf("identical diff = %+v warnings=%v", diff, warnings)
		}
		if diff.BaseLines != 2 || diff.RevisedLines != 2 {
			t.Fatalf("line counts = %d/%d, want 2/2", diff.BaseLines, diff.RevisedLines)
		}
	})

	t.Run("added line", func(t *testing.T) {
		diff, _ := buildCompareTextDiff("alpha\nbeta\n", "alpha\nnew\nbeta\n", false)
		if !diff.Changed || diff.AddedLines != 1 || len(diff.Hunks) != 1 {
			t.Fatalf("added diff = %+v", diff)
		}
		hunk := diff.Hunks[0]
		if hunk.Kind != "added" || hunk.RevisedStart != 2 || hunk.RevisedEnd != 2 || len(hunk.BaseLines) != 0 {
			t.Fatalf("added hunk = %+v", hunk)
		}
		if len(hunk.RevisedLines) != 1 || hunk.RevisedLines[0] != "new" {
			t.Fatalf("added hunk lines = %v", hunk.RevisedLines)
		}
	})

	t.Run("removed line", func(t *testing.T) {
		diff, _ := buildCompareTextDiff("alpha\nold\nbeta\n", "alpha\nbeta\n", false)
		if diff.RemovedLines != 1 || len(diff.Hunks) != 1 || diff.Hunks[0].Kind != "removed" {
			t.Fatalf("removed diff = %+v", diff)
		}
		if diff.Hunks[0].BaseStart != 2 || diff.Hunks[0].BaseEnd != 2 {
			t.Fatalf("removed hunk = %+v", diff.Hunks[0])
		}
	})

	t.Run("changed line", func(t *testing.T) {
		diff, _ := buildCompareTextDiff("alpha\nbeta\n", "alpha\nBETA changed\n", false)
		if diff.ChangedLines != 1 || len(diff.Hunks) != 1 || diff.Hunks[0].Kind != "changed" {
			t.Fatalf("changed diff = %+v", diff)
		}
		hunk := diff.Hunks[0]
		if hunk.BaseStart != 2 || hunk.BaseEnd != 2 || hunk.RevisedStart != 2 || hunk.RevisedEnd != 2 {
			t.Fatalf("changed hunk = %+v", hunk)
		}
		if len(hunk.BaseLines) != 1 || hunk.BaseLines[0] != "beta" || len(hunk.RevisedLines) != 1 || hunk.RevisedLines[0] != "BETA changed" {
			t.Fatalf("changed lines = %+v", hunk)
		}
	})

	t.Run("ignore whitespace", func(t *testing.T) {
		without, _ := buildCompareTextDiff("  alpha   beta\n", "alpha beta\n", false)
		if !without.Changed {
			t.Fatal("whitespace difference should be reported without ignoreWhitespace")
		}
		with, _ := buildCompareTextDiff("  alpha   beta\n", "alpha beta\n", true)
		if with.Changed || len(with.Hunks) != 0 {
			t.Fatalf("whitespace diff should be ignored: %+v", with)
		}
	})

	t.Run("truncates long input", func(t *testing.T) {
		var base strings.Builder
		var revised strings.Builder
		for index := 0; index < CompareMaxPageLines+5; index++ {
			fmt.Fprintf(&base, "line %d\n", index)
			fmt.Fprintf(&revised, "line %d\n", index)
		}
		diff, warnings := buildCompareTextDiff(base.String(), revised.String(), false)
		if !diff.Truncated || len(warnings) == 0 {
			t.Fatalf("expected truncation, diff=%+v warnings=%v", diff, warnings)
		}
		if diff.BaseLines != CompareMaxPageLines+5 || diff.RevisedLines != CompareMaxPageLines+5 {
			t.Fatalf("line counts = %d/%d, want %d", diff.BaseLines, diff.RevisedLines, CompareMaxPageLines+5)
		}
	})
}

func TestComparePDFsTextOnlyWithFakeRunner(t *testing.T) {
	base, revised := compareTestPairs(t)
	directory := t.TempDir()

	runner := &compareFakeRunner{
		text: func(input string, page int) (string, error) {
			if page == 1 {
				if strings.Contains(filepath.Base(input), "base") {
					return "alpha\nbeta\n", nil
				}
				return "alpha\nbeta revised\n", nil
			}
			return "same page\n", nil
		},
	}

	var progress []CompareProgress
	output, compareErr := ComparePDFs(context.Background(), runner, CompareRequest{
		BasePath:    base,
		RevisedPath: revised,
		OutputDir:   directory,
	}, CompareOptions{Mode: CompareModeText, Threshold: CompareDefaultThreshold}, func(update CompareProgress) {
		progress = append(progress, update)
	})
	if compareErr != nil {
		t.Fatalf("compare text: %v", compareErr)
	}
	if output.Report.Mode != CompareModeText || output.Report.SchemaVersion != 1 {
		t.Fatalf("report header = %+v", output.Report)
	}
	if output.Report.Summary.PagesCompared != 2 || output.Report.Summary.TextChangedPages != 1 || output.Report.Summary.TextHunks != 1 {
		t.Fatalf("summary = %+v", output.Report.Summary)
	}
	if output.Report.Summary.VisualComparedPages != 0 || output.Report.Summary.DiffImages != 0 {
		t.Fatalf("text-only summary should not compare pixels: %+v", output.Report.Summary)
	}
	if output.Report.Summary.Identical || output.Report.Summary.TextChangedLines != 1 {
		t.Fatalf("summary identity = %+v", output.Report.Summary)
	}
	if output.Report.Base.Name != "base.pdf" || output.Report.Revised.Name != "revised.pdf" {
		t.Fatalf("input names = %+v / %+v", output.Report.Base, output.Report.Revised)
	}
	if len(progress) != 2 || progress[0].Current != 1 || progress[1].Current != 2 || progress[1].Total != 2 {
		t.Fatalf("progress = %+v", progress)
	}
	for _, name := range runner.callNames() {
		if name != "pdftotext" {
			t.Fatalf("text-only mode ran unexpected command %q", name)
		}
	}

	stored, raw := readCompareReport(t, directory)
	if stored.Summary != output.Report.Summary {
		t.Fatalf("re-parsed summary = %+v, want %+v", stored.Summary, output.Report.Summary)
	}
	if strings.Contains(string(raw), filepath.Dir(base)) || strings.Contains(string(raw), directory) {
		t.Fatalf("report leaks an absolute path:\n%s", raw)
	}
	if len(stored.Pages) != 2 || stored.Pages[0].Text == nil || !stored.Pages[0].Text.Changed {
		t.Fatalf("page 1 text diff = %+v", stored.Pages)
	}
	if stored.Pages[1].Text == nil || stored.Pages[1].Text.Changed {
		t.Fatalf("page 2 should be text-identical: %+v", stored.Pages[1])
	}
}

func TestComparePDFsVisualModesAndDeterministicReport(t *testing.T) {
	base, revised := compareTestPairs(t)

	makeRunner := func() *compareFakeRunner {
		return &compareFakeRunner{
			text: func(input string, page int) (string, error) {
				return "same text\n", nil
			},
			render: func(input string, page, dpi int, prefix string) error {
				isBase := strings.Contains(filepath.Base(input), "base")
				switch page {
				case 1:
					compareWritePNG(t, prefix+".png", 100, 100, compareBlockPixel(100, 100, image.Rect(10, 10, 30, 30), 20, 40, 200))
				case 2:
					if isBase {
						compareWritePNG(t, prefix+".png", 100, 100, compareBlockPixel(100, 100, image.Rect(10, 10, 30, 30), 20, 40, 200))
					} else {
						compareWritePNG(t, prefix+".png", 100, 100, compareBlockPixel(100, 100, image.Rect(10, 10, 30, 30), 200, 40, 20))
					}
				}
				return nil
			},
		}
	}

	firstDir := t.TempDir()
	secondDir := t.TempDir()
	firstOutput, firstErr := ComparePDFs(context.Background(), makeRunner(), CompareRequest{
		BasePath:    base,
		RevisedPath: revised,
		OutputDir:   firstDir,
	}, CompareOptions{Mode: CompareModeBoth, VisualDPI: 72, Threshold: CompareDefaultThreshold}, nil)
	if firstErr != nil {
		t.Fatalf("compare both: %v", firstErr)
	}
	if _, secondErr := ComparePDFs(context.Background(), makeRunner(), CompareRequest{
		BasePath:    base,
		RevisedPath: revised,
		OutputDir:   secondDir,
	}, CompareOptions{Mode: CompareModeBoth, VisualDPI: 72, Threshold: CompareDefaultThreshold}, nil); secondErr != nil {
		t.Fatalf("compare both second run: %v", secondErr)
	}

	firstReport, firstRaw := readCompareReport(t, firstDir)
	_, secondRaw := readCompareReport(t, secondDir)
	if !bytes.Equal(firstRaw, secondRaw) {
		t.Fatalf("report JSON is not deterministic:\nfirst:\n%s\nsecond:\n%s", firstRaw, secondRaw)
	}
	if firstReport.Summary.TextChangedPages != 0 || firstReport.Summary.VisualChangedPages != 1 || firstReport.Summary.DiffImages != 1 {
		t.Fatalf("summary = %+v", firstReport.Summary)
	}
	if firstOutput.Report.Summary.Identical {
		t.Fatal("different pages should not be identical")
	}
	if len(firstOutput.DiffFiles) != 1 || firstOutput.DiffFiles[0] != "diff/page-0002.png" {
		t.Fatalf("diff files = %v", firstOutput.DiffFiles)
	}
	if _, err := os.Stat(filepath.Join(firstDir, "diff", "page-0001.png")); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("identical page should not write a diff image (stat err = %v)", err)
	}
	if _, err := os.Stat(filepath.Join(firstDir, "diff", "page-0002.png")); err != nil {
		t.Fatalf("changed page diff image missing: %v", err)
	}

	page1 := firstReport.Pages[0]
	page2 := firstReport.Pages[1]
	if page1.Visual == nil || page1.Visual.Metrics == nil || page1.Visual.Metrics.DiffPixels != 0 || page1.Visual.DiffImage != "" {
		t.Fatalf("page 1 visual = %+v", page1.Visual)
	}
	if page1.Visual.Metrics.PSNR != nil {
		t.Fatalf("identical page PSNR = %v, want nil", *page1.Visual.Metrics.PSNR)
	}
	if page2.Visual == nil || page2.Visual.Metrics == nil || page2.Visual.Metrics.DiffPixels <= 0 || page2.Visual.DiffImage != "diff/page-0002.png" {
		t.Fatalf("page 2 visual = %+v", page2.Visual)
	}
	if page2.Visual.Metrics.PSNR == nil || page2.Visual.Metrics.SSIM >= 1 {
		t.Fatalf("page 2 metrics = %+v", page2.Visual.Metrics)
	}
	if page2.Visual.Metrics.DiffBounds == nil || page2.Visual.Metrics.DiffBounds.Width <= 0 || page2.Visual.Metrics.DiffBounds.Height <= 0 {
		t.Fatalf("page 2 bounds = %+v", page2.Visual.Metrics.DiffBounds)
	}

	diffFile, err := os.Open(filepath.Join(firstDir, "diff", "page-0002.png"))
	if err != nil {
		t.Fatalf("open diff PNG: %v", err)
	}
	config, err := png.DecodeConfig(diffFile)
	_ = diffFile.Close()
	if err != nil || config.Width != 100 || config.Height != 100 {
		t.Fatalf("diff PNG config = %+v err=%v", config, err)
	}

	var raw map[string]any
	if err := json.Unmarshal(firstRaw, &raw); err != nil {
		t.Fatalf("parse raw report: %v", err)
	}
	pages := raw["pages"].([]any)
	metrics := pages[0].(map[string]any)["visual"].(map[string]any)["metrics"].(map[string]any)
	if metrics["psnr"] != nil {
		t.Fatalf("raw identical page psnr = %v, want null", metrics["psnr"])
	}
}

func TestComparePDFsPageCountDifferences(t *testing.T) {
	dir := t.TempDir()
	base := filepath.Join(dir, "base.pdf")
	revised := filepath.Join(dir, "revised.pdf")
	writeCompareFixturePDF(t, base, []compareFixturePage{{Lines: []string{"one"}}, {Lines: []string{"two"}}})
	writeCompareFixturePDF(t, revised, []compareFixturePage{
		{Lines: []string{"one"}},
		{Lines: []string{"two"}},
		{Lines: []string{"three"}},
		{Lines: []string{"four"}},
	})

	runner := &compareFakeRunner{
		text: func(input string, page int) (string, error) {
			return fmt.Sprintf("page %d\n", page), nil
		},
	}
	outputDir := filepath.Join(t.TempDir(), "out")
	output, err := ComparePDFs(context.Background(), runner, CompareRequest{
		BasePath: base, RevisedPath: revised, OutputDir: outputDir,
	}, CompareOptions{Mode: CompareModeText, Threshold: CompareDefaultThreshold}, nil)
	if err != nil {
		t.Fatalf("compare added pages: %v", err)
	}
	if output.Report.Summary.PagesCompared != 2 || output.Report.Summary.PagesAdded != 2 || output.Report.Summary.PagesRemoved != 0 {
		t.Fatalf("summary = %+v", output.Report.Summary)
	}
	if output.Report.Summary.Identical {
		t.Fatal("added pages must not be identical")
	}
	if len(output.Report.Pages) != 4 || output.Report.Pages[2].Status != "added" || !output.Report.Pages[2].Added || output.Report.Pages[3].Status != "added" {
		t.Fatalf("added pages = %+v", output.Report.Pages)
	}
	if output.Report.Pages[2].Text != nil || output.Report.Pages[2].Visual != nil {
		t.Fatalf("added page must not compare text or pixels: %+v", output.Report.Pages[2])
	}
	if len(runner.callNames()) != 4 {
		t.Fatalf("text extraction calls = %v, want 4 (two compared pages only)", runner.callNames())
	}

	// Reverse direction: pages disappear from the revised PDF.
	reverseBase := filepath.Join(dir, "reverse-base.pdf")
	reverseRevised := filepath.Join(dir, "reverse-revised.pdf")
	writeCompareFixturePDF(t, reverseBase, []compareFixturePage{
		{Lines: []string{"one"}}, {Lines: []string{"two"}}, {Lines: []string{"three"}},
	})
	writeCompareFixturePDF(t, reverseRevised, []compareFixturePage{{Lines: []string{"one"}}})
	reverseOutputDir := filepath.Join(t.TempDir(), "out")
	reverseOutput, reverseErr := ComparePDFs(context.Background(), runner, CompareRequest{
		BasePath: reverseBase, RevisedPath: reverseRevised, OutputDir: reverseOutputDir,
	}, CompareOptions{Mode: CompareModeText, Threshold: CompareDefaultThreshold}, nil)
	if reverseErr != nil {
		t.Fatalf("compare removed pages: %v", reverseErr)
	}
	if reverseOutput.Report.Summary.PagesCompared != 1 || reverseOutput.Report.Summary.PagesRemoved != 2 || len(reverseOutput.Report.Pages) != 3 {
		t.Fatalf("reverse summary = %+v pages=%+v", reverseOutput.Report.Summary, reverseOutput.Report.Pages)
	}
	if reverseOutput.Report.Pages[1].Status != "removed" || !reverseOutput.Report.Pages[1].Removed {
		t.Fatalf("removed page = %+v", reverseOutput.Report.Pages[1])
	}
}

func compareSinglePagePairs(t *testing.T) (string, string) {
	t.Helper()

	dir := t.TempDir()
	base := filepath.Join(dir, "base.pdf")
	revised := filepath.Join(dir, "revised.pdf")
	writeCompareFixturePDF(t, base, []compareFixturePage{{Lines: []string{"page one"}}})
	writeCompareFixturePDF(t, revised, []compareFixturePage{{Lines: []string{"page one"}}})
	return base, revised
}

func TestComparePDFsPageSizeMismatchPadsTopLeft(t *testing.T) {
	base, revised := compareSinglePagePairs(t)
	runner := &compareFakeRunner{
		render: func(input string, page, dpi int, prefix string) error {
			isBase := strings.Contains(filepath.Base(input), "base")
			width := 120
			if isBase {
				width = 100
			}
			// Identical content at the top-left, different canvas widths.
			compareWritePNG(t, prefix+".png", width, 100, compareBlockPixel(width, 100, image.Rect(10, 10, 40, 40), 10, 20, 30))
			return nil
		},
	}
	outputDir := filepath.Join(t.TempDir(), "out")
	output, err := ComparePDFs(context.Background(), runner, CompareRequest{
		BasePath: base, RevisedPath: revised, OutputDir: outputDir,
	}, CompareOptions{Mode: CompareModeVisual, VisualDPI: 72, Threshold: CompareDefaultThreshold}, nil)
	if err != nil {
		t.Fatalf("compare size mismatch: %v", err)
	}
	if len(runner.callNames()) != 2 {
		t.Fatalf("visual-only calls = %v", runner.callNames())
	}
	for _, call := range runner.callNames() {
		if call != "pdftoppm" {
			t.Fatalf("visual-only mode ran unexpected command %q", call)
		}
	}
	page := output.Report.Pages[0]
	if page.Visual == nil || !page.Visual.SizeMismatch {
		t.Fatalf("visual mismatch flag = %+v", page.Visual)
	}
	if page.Visual.BaseWidth != 100 || page.Visual.BaseHeight != 100 || page.Visual.RevisedWidth != 120 || page.Visual.RevisedHeight != 100 {
		t.Fatalf("original sizes = %+v", page.Visual)
	}
	if page.Visual.Width != 120 || page.Visual.Height != 100 {
		t.Fatalf("compared canvas = %dx%d, want 120x100", page.Visual.Width, page.Visual.Height)
	}
	if page.Visual.Metrics == nil || page.Visual.Metrics.DiffPixels != 0 || page.Visual.DiffImage != "" {
		t.Fatalf("padded pages should match: %+v", page.Visual.Metrics)
	}
	if len(page.Warnings) == 0 || !strings.Contains(strings.Join(page.Warnings, " "), "padded") {
		t.Fatalf("size mismatch warning missing: %v", page.Warnings)
	}
	if output.Report.Summary.VisualChangedPages != 0 || output.Report.Summary.SizeMismatchPages != 1 || output.Report.Summary.Identical {
		t.Fatalf("summary = %+v", output.Report.Summary)
	}
}

func TestComparePDFsThresholdControlsDiffPixels(t *testing.T) {
	base, revised := compareSinglePagePairs(t)
	runner := &compareFakeRunner{
		render: func(input string, page, dpi int, prefix string) error {
			isBase := strings.Contains(filepath.Base(input), "base")
			value := uint8(100)
			if !isBase {
				value = 116 // 16 units brighter
			}
			compareWritePNG(t, prefix+".png", 40, 40, compareSolidPixel(value, value, value))
			return nil
		},
	}

	highDir := filepath.Join(t.TempDir(), "high")
	highOutput, highErr := ComparePDFs(context.Background(), runner, CompareRequest{
		BasePath: base, RevisedPath: revised, OutputDir: highDir,
	}, CompareOptions{Mode: CompareModeVisual, VisualDPI: 72, Threshold: 24}, nil)
	if highErr != nil {
		t.Fatalf("high threshold compare: %v", highErr)
	}
	if highOutput.Report.Pages[0].Visual.Metrics.DiffPixels != 0 || highOutput.Report.Summary.DiffImages != 0 {
		t.Fatalf("threshold 24 should suppress the 16-level difference: %+v", highOutput.Report.Pages[0].Visual.Metrics)
	}

	lowDir := filepath.Join(t.TempDir(), "low")
	lowOutput, lowErr := ComparePDFs(context.Background(), runner, CompareRequest{
		BasePath: base, RevisedPath: revised, OutputDir: lowDir,
	}, CompareOptions{Mode: CompareModeVisual, VisualDPI: 72, Threshold: 10}, nil)
	if lowErr != nil {
		t.Fatalf("low threshold compare: %v", lowErr)
	}
	if lowOutput.Report.Pages[0].Visual.Metrics.DiffPixels == 0 || lowOutput.Report.Summary.DiffImages != 1 {
		t.Fatalf("threshold 10 should detect the difference: %+v", lowOutput.Report.Pages[0].Visual.Metrics)
	}
}

func TestComparePDFsEncryptedAndMalformedInputs(t *testing.T) {
	dir := t.TempDir()
	plain := filepath.Join(dir, "plain.pdf")
	writeCompareFixturePDF(t, plain, []compareFixturePage{{Lines: []string{"secret"}}})
	encrypted := filepath.Join(dir, "encrypted.pdf")
	encryptPDFForTest(t, plain, encrypted, "user-secret", "owner-secret")

	runner := &compareFakeRunner{}
	_, encryptedErr := ComparePDFs(context.Background(), runner, CompareRequest{
		BasePath: encrypted, RevisedPath: plain, OutputDir: filepath.Join(dir, "out"),
	}, CompareOptions{Mode: CompareModeText, Threshold: CompareDefaultThreshold}, nil)
	if encryptedErr == nil || encryptedErr.Code != ErrorCodeCompareEncrypted {
		t.Fatalf("encrypted error = %+v, want %s", encryptedErr, ErrorCodeCompareEncrypted)
	}
	if len(runner.callNames()) != 0 {
		t.Fatalf("encrypted input reached commands: %v", runner.callNames())
	}

	malformed := filepath.Join(dir, "malformed.pdf")
	if err := os.WriteFile(malformed, []byte("this is not a PDF"), 0o644); err != nil {
		t.Fatalf("write malformed PDF: %v", err)
	}
	_, malformedErr := ComparePDFs(context.Background(), runner, CompareRequest{
		BasePath: plain, RevisedPath: malformed, OutputDir: filepath.Join(dir, "out2"),
	}, CompareOptions{Mode: CompareModeText, Threshold: CompareDefaultThreshold}, nil)
	if malformedErr == nil || malformedErr.Code != ErrorCodeCompareInputInvalid {
		t.Fatalf("malformed error = %+v, want %s", malformedErr, ErrorCodeCompareInputInvalid)
	}
}

func TestComparePDFsCancellationAndPageLimit(t *testing.T) {
	base, revised := compareTestPairs(t)
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	_, canceledErr := ComparePDFs(ctx, &compareFakeRunner{}, CompareRequest{
		BasePath: base, RevisedPath: revised, OutputDir: t.TempDir(),
	}, CompareOptions{Mode: CompareModeText, Threshold: CompareDefaultThreshold}, nil)
	if canceledErr == nil || canceledErr.Code != "CANCELED" {
		t.Fatalf("pre-canceled error = %+v, want CANCELED", canceledErr)
	}

	pageCtx, pageCancel := context.WithCancel(context.Background())
	runner := &compareFakeRunner{
		text: func(input string, page int) (string, error) {
			if page == 1 {
				pageCancel()
			}
			return "line\n", nil
		},
	}
	outputDir := filepath.Join(t.TempDir(), "canceled-out")
	_, midErr := ComparePDFs(pageCtx, runner, CompareRequest{
		BasePath: base, RevisedPath: revised, OutputDir: outputDir,
	}, CompareOptions{Mode: CompareModeText, Threshold: CompareDefaultThreshold}, nil)
	if midErr == nil || midErr.Code != "CANCELED" {
		t.Fatalf("mid-run cancellation error = %+v, want CANCELED", midErr)
	}

	large := filepath.Join(t.TempDir(), "large.pdf")
	testutil.WriteBlankPDF(t, large, CompareMaxPages+1)
	_, limitErr := ComparePDFs(context.Background(), &compareFakeRunner{}, CompareRequest{
		BasePath: large, RevisedPath: revised, OutputDir: filepath.Join(t.TempDir(), "limit-out"),
	}, CompareOptions{Mode: CompareModeText, Threshold: CompareDefaultThreshold}, nil)
	if limitErr == nil || limitErr.Code != ErrorCodeComparePageLimit {
		t.Fatalf("page limit error = %+v, want %s", limitErr, ErrorCodeComparePageLimit)
	}
}

func TestComparePDFsTextFailureAndMissingRuntime(t *testing.T) {
	base, revised := compareTestPairs(t)
	runner := &compareFakeRunner{
		text: func(input string, page int) (string, error) {
			return "", errors.New("boom")
		},
	}
	_, textErr := ComparePDFs(context.Background(), runner, CompareRequest{
		BasePath: base, RevisedPath: revised, OutputDir: t.TempDir(),
	}, CompareOptions{Mode: CompareModeText, Threshold: CompareDefaultThreshold}, nil)
	if textErr == nil || textErr.Code != ErrorCodeCompareTextFailed {
		t.Fatalf("text failure = %+v, want %s", textErr, ErrorCodeCompareTextFailed)
	}

	original := compareLookPath
	t.Cleanup(func() { compareLookPath = original })
	compareLookPath = func(name string) (string, error) {
		if name == "pdftoppm" {
			return "", errors.New("missing")
		}
		return "/usr/bin/" + name, nil
	}
	_, missingErr := ComparePDFs(context.Background(), runner, CompareRequest{
		BasePath: base, RevisedPath: revised, OutputDir: t.TempDir(),
	}, CompareOptions{Mode: CompareModeVisual, Threshold: CompareDefaultThreshold}, nil)
	if missingErr == nil || missingErr.Code != ErrorCodeComparePDFToPPMissing {
		t.Fatalf("missing pdftoppm = %+v, want %s", missingErr, ErrorCodeComparePDFToPPMissing)
	}
}

func TestComparePDFsRealPopplerIntegration(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping real poppler integration test in -short mode")
	}
	if _, err := exec.LookPath("pdftotext"); err != nil {
		t.Skip("pdftotext is not installed")
	}
	if _, err := exec.LookPath("pdftoppm"); err != nil {
		t.Skip("pdftoppm is not installed")
	}

	dir := t.TempDir()
	base := filepath.Join(dir, "base.pdf")
	revised := filepath.Join(dir, "revised.pdf")
	writeCompareFixturePDF(t, base, []compareFixturePage{
		{
			Lines: []string{"Same heading", "Shared body line"},
			Rect:  &compareFixtureRect{X: 20, Y: 20, Width: 120, Height: 80, R: 30, G: 80, B: 200},
		},
		{
			Lines:     []string{"Second page line"},
			Rect:      &compareFixtureRect{X: 20, Y: 20, Width: 80, Height: 60, R: 40, G: 160, B: 60},
			TextWhite: true,
		},
	})
	writeCompareFixturePDF(t, revised, []compareFixturePage{
		{
			Lines: []string{"Same heading", "Shared body line"},
			Rect:  &compareFixtureRect{X: 20, Y: 20, Width: 120, Height: 80, R: 210, G: 50, B: 30},
		},
		{
			Lines:     []string{"Second page line changed"},
			Rect:      &compareFixtureRect{X: 20, Y: 20, Width: 80, Height: 60, R: 40, G: 160, B: 60},
			TextWhite: true,
		},
	})

	outputDir := filepath.Join(t.TempDir(), "out")
	output, compareErr := ComparePDFs(context.Background(), nil, CompareRequest{
		BasePath: base, RevisedPath: revised, OutputDir: outputDir,
	}, CompareOptions{Mode: CompareModeBoth, VisualDPI: 72, Threshold: CompareDefaultThreshold}, nil)
	if compareErr != nil {
		t.Fatalf("real compare: %v", compareErr)
	}
	summary := output.Report.Summary
	if summary.PagesCompared != 2 {
		t.Fatalf("pages compared = %d, want 2", summary.PagesCompared)
	}
	if summary.TextChangedPages != 1 {
		t.Fatalf("text changed pages = %d, want 1 (page 2): %+v", summary.TextChangedPages, output.Report.Pages)
	}
	if summary.VisualChangedPages != 1 {
		t.Fatalf("visual changed pages = %d, want 1 (page 1): %+v", summary.VisualChangedPages, output.Report.Pages)
	}
	if summary.DiffImages != 1 {
		t.Fatalf("diff images = %d, want 1", summary.DiffImages)
	}
	page1 := output.Report.Pages[0]
	page2 := output.Report.Pages[1]
	if page1.Text == nil || page1.Text.Changed {
		t.Fatalf("page 1 text should match: %+v", page1.Text)
	}
	if page1.Visual == nil || page1.Visual.Metrics == nil || page1.Visual.Metrics.DiffPixels == 0 || page1.Visual.DiffImage == "" {
		t.Fatalf("page 1 visual diff missing: %+v", page1.Visual)
	}
	if page2.Text == nil || !page2.Text.Changed || len(page2.Text.Hunks) == 0 {
		t.Fatalf("page 2 text diff missing: %+v", page2.Text)
	}
	if page2.Visual == nil || page2.Visual.Metrics == nil || page2.Visual.Metrics.DiffPixels != 0 {
		t.Fatalf("page 2 should be visually identical: %+v", page2.Visual)
	}
	if _, err := os.Stat(filepath.Join(outputDir, filepath.FromSlash(page1.Visual.DiffImage))); err != nil {
		t.Fatalf("real diff image missing: %v", err)
	}
}
