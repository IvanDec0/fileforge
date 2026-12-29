package pdf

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
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"testing"

	"fileforge-desktop/internal/models"
	"fileforge-desktop/internal/pdf/engine"
	"fileforge-desktop/internal/verify"
)

type pdfCompareStubRunner struct {
	mu     sync.Mutex
	calls  []string
	text   func(input string, page int) (string, error)
	render func(input string, page, dpi int, prefix string) error
}

func (r *pdfCompareStubRunner) Output(ctx context.Context, name string, args []string) ([]byte, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	r.mu.Lock()
	r.calls = append(r.calls, name+" "+strings.Join(args, " "))
	r.mu.Unlock()

	switch name {
	case "pdftotext":
		page := pdfCompareFlagInt(args, "-f")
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
		page := pdfCompareFlagInt(args, "-f")
		dpi := pdfCompareFlagInt(args, "-r")
		input := ""
		prefix := ""
		if len(args) >= 2 {
			input = args[len(args)-2]
			prefix = args[len(args)-1]
		}
		if r.render == nil {
			return nil, errors.New("stub runner has no render handler")
		}
		if err := r.render(input, page, dpi, prefix); err != nil {
			return nil, err
		}
		return nil, nil
	default:
		return nil, fmt.Errorf("unexpected command %q", name)
	}
}

func (r *pdfCompareStubRunner) callNames() []string {
	r.mu.Lock()
	defer r.mu.Unlock()
	names := make([]string, 0, len(r.calls))
	for _, call := range r.calls {
		names = append(names, strings.Fields(call)[0])
	}
	return names
}

func pdfCompareFlagInt(args []string, flag string) int {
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

func pdfCompareWritePNG(t *testing.T, path string, width, height int, pixel func(x, y int) color.RGBA) {
	t.Helper()

	canvas := image.NewRGBA(image.Rect(0, 0, width, height))
	for y := 0; y < height; y++ {
		for x := 0; x < width; x++ {
			canvas.SetRGBA(x, y, pixel(x, y))
		}
	}
	var buffer bytes.Buffer
	if err := png.Encode(&buffer, canvas); err != nil {
		t.Fatalf("encode PNG: %v", err)
	}
	if err := os.WriteFile(path, buffer.Bytes(), 0o644); err != nil {
		t.Fatalf("write PNG: %v", err)
	}
}

func pdfCompareSolid(r, g, b uint8) func(x, y int) color.RGBA {
	return func(x, y int) color.RGBA {
		return color.RGBA{R: r, G: g, B: b, A: 255}
	}
}

func pdfCompareBlock(width, height int, block image.Rectangle, r, g, b uint8) func(x, y int) color.RGBA {
	return func(x, y int) color.RGBA {
		if image.Pt(x, y).In(block) {
			return color.RGBA{R: r, G: g, B: b, A: 255}
		}
		return color.RGBA{R: 255, G: 255, B: 255, A: 255}
	}
}

func pdfCompareWriteFakeBin(t *testing.T, dir, name string) {
	t.Helper()
	script := filepath.Join(dir, name)
	if err := os.WriteFile(script, []byte("#!/bin/sh\nexit 0\n"), 0o755); err != nil {
		t.Fatalf("write fake binary %s: %v", name, err)
	}
}

func pdfCompareInstallFakeBins(t *testing.T, names ...string) string {
	t.Helper()
	if runtime.GOOS == "windows" {
		t.Skip("fake poppler scripts require a POSIX shell path")
	}
	binDir := t.TempDir()
	for _, name := range names {
		pdfCompareWriteFakeBin(t, binDir, name)
	}
	t.Setenv("PATH", binDir+string(os.PathListSeparator)+os.Getenv("PATH"))
	return binDir
}

func pdfCompareRequest(inputs []string, mode string, outputDir string, options map[string]any) models.JobRequest {
	return models.JobRequest{
		ToolID:     ToolIDPDFCompare,
		Mode:       mode,
		InputPaths: inputs,
		OutputDir:  outputDir,
		Options:    options,
	}
}

func pdfComparePairFiles(t *testing.T, pages int) (string, string, string) {
	t.Helper()
	dir := t.TempDir()
	base := filepath.Join(dir, "original.pdf")
	revised := filepath.Join(dir, "revised.pdf")
	writeTextPagesPDFForTool(t, base, pages)
	writeTextPagesPDFForTool(t, revised, pages)
	return dir, base, revised
}

func TestPDFCompareToolManifest(t *testing.T) {
	tool := NewPDFCompareTool()
	manifest := tool.Manifest()

	if manifest.ToolID != ToolIDPDFCompare || tool.Capability() != ToolIDPDFCompare {
		t.Fatalf("identity = %+v / %q", manifest, tool.Capability())
	}
	if manifest.Domain != "pdf" {
		t.Fatalf("domain = %q, want pdf", manifest.Domain)
	}
	if !manifest.SupportsSingle || manifest.SupportsBatch {
		t.Fatalf("capabilities = single:%v batch:%v, want single only", manifest.SupportsSingle, manifest.SupportsBatch)
	}
	if strings.Join(manifest.InputExtensions, ",") != "pdf" {
		t.Fatalf("input extensions = %v", manifest.InputExtensions)
	}
	if strings.Join(manifest.OutputExtensions, ",") != "json,png" {
		t.Fatalf("output extensions = %v", manifest.OutputExtensions)
	}
	if strings.Join(manifest.RuntimeDeps, ",") != "pdftotext,pdftoppm" {
		t.Fatalf("runtime deps = %v", manifest.RuntimeDeps)
	}
	if manifest.MaxWorkers != 1 {
		t.Fatalf("max workers = %d, want 1", manifest.MaxWorkers)
	}
}

func TestPDFCompareToolPlanResolvesDirectoryAndOptions(t *testing.T) {
	pdfCompareInstallFakeBins(t, "pdftotext", "pdftoppm")
	dir, base, revised := pdfComparePairFiles(t, 2)

	tool := NewPDFCompareTool()
	plan, planErr := tool.Plan(context.Background(), pdfCompareRequest([]string{base, revised}, "single", "", map[string]any{
		"mode":             "text",
		"visualDpi":        96,
		"threshold":        12,
		"ignoreWhitespace": true,
	}))
	if planErr != nil {
		t.Fatalf("plan: %v", planErr)
	}
	if !plan.Success || len(plan.Outputs) != 1 {
		t.Fatalf("plan = %+v", plan)
	}
	planned := plan.Outputs[0]
	if planned.OutputKind != pageOpOutputKindDirectory {
		t.Fatalf("output kind = %q, want directory", planned.OutputKind)
	}
	wantPath := filepath.Join(dir, "original_compare")
	if planned.OutputPath != wantPath {
		t.Fatalf("output path = %q, want %q", planned.OutputPath, wantPath)
	}
	if planned.InputPath != base {
		t.Fatalf("planned input = %q, want base %q", planned.InputPath, base)
	}
	if planned.Adjusted {
		t.Fatalf("unexpected adjusted flag: %+v", planned)
	}
	if _, statErr := os.Stat(wantPath); !errors.Is(statErr, os.ErrNotExist) {
		t.Fatalf("plan must not create the output folder (stat err = %v)", statErr)
	}
	if plan.EffectiveOptions["mode"] != "text" ||
		plan.EffectiveOptions["visualDpi"] != 96 ||
		plan.EffectiveOptions["threshold"] != 12 ||
		plan.EffectiveOptions["ignoreWhitespace"] != true {
		t.Fatalf("effective options = %+v", plan.EffectiveOptions)
	}
	if len(plan.Warnings) != 0 {
		t.Fatalf("unexpected warnings for matching page counts in text mode: %v", plan.Warnings)
	}

	explicitDir := t.TempDir()
	explicitPlan, explicitErr := tool.Plan(context.Background(), pdfCompareRequest([]string{base, revised}, "single", explicitDir, nil))
	if explicitErr != nil {
		t.Fatalf("plan explicit output dir: %v", explicitErr)
	}
	if explicitPlan.Outputs[0].OutputPath != filepath.Join(explicitDir, "original_compare") {
		t.Fatalf("explicit output = %q", explicitPlan.Outputs[0].OutputPath)
	}
	if explicitPlan.EffectiveOptions["mode"] != engine.CompareModeBoth ||
		explicitPlan.EffectiveOptions["visualDpi"] != engine.CompareDefaultDPI ||
		explicitPlan.EffectiveOptions["threshold"] != engine.CompareDefaultThreshold ||
		explicitPlan.EffectiveOptions["ignoreWhitespace"] != false {
		t.Fatalf("default effective options = %+v", explicitPlan.EffectiveOptions)
	}
}

func TestPDFCompareToolPlanWarnsOnPageCountAndSizePolicy(t *testing.T) {
	pdfCompareInstallFakeBins(t, "pdftotext", "pdftoppm")
	dir := t.TempDir()
	base := filepath.Join(dir, "base.pdf")
	revised := filepath.Join(dir, "revised.pdf")
	writeTextPagesPDFForTool(t, base, 1)
	writeTextPagesPDFForTool(t, revised, 2)

	plan, planErr := NewPDFCompareTool().Plan(context.Background(), pdfCompareRequest([]string{base, revised}, "single", "", nil))
	if planErr != nil {
		t.Fatalf("plan: %v", planErr)
	}
	joined := strings.Join(plan.Warnings, "\n")
	if !strings.Contains(joined, "extra pages") {
		t.Fatalf("page count warning missing: %v", plan.Warnings)
	}
	if !strings.Contains(joined, "padded with white") {
		t.Fatalf("size mismatch policy warning missing: %v", plan.Warnings)
	}
}

func TestPDFCompareToolPlanCollisionSafe(t *testing.T) {
	pdfCompareInstallFakeBins(t, "pdftotext", "pdftoppm")
	dir, base, revised := pdfComparePairFiles(t, 1)

	first := filepath.Join(dir, "original_compare")
	if err := os.Mkdir(first, 0o755); err != nil {
		t.Fatalf("create first collision: %v", err)
	}
	if err := os.WriteFile(filepath.Join(first, "keep.txt"), []byte("keep"), 0o644); err != nil {
		t.Fatalf("write marker: %v", err)
	}
	second := filepath.Join(dir, "original_compare-2")
	if err := os.Mkdir(second, 0o755); err != nil {
		t.Fatalf("create second collision: %v", err)
	}

	plan, planErr := NewPDFCompareTool().Plan(context.Background(), pdfCompareRequest([]string{base, revised}, "single", "", nil))
	if planErr != nil {
		t.Fatalf("plan: %v", planErr)
	}
	want := filepath.Join(dir, "original_compare-3")
	if plan.Outputs[0].OutputPath != want {
		t.Fatalf("planned output = %q, want %q", plan.Outputs[0].OutputPath, want)
	}
	if !plan.Outputs[0].Adjusted || len(plan.Outputs[0].Warnings) == 0 {
		t.Fatalf("expected adjusted warning: %+v", plan.Outputs[0])
	}
	if len(plan.Warnings) == 0 {
		t.Fatal("plan warnings should include the collision notice")
	}
	if data, err := os.ReadFile(filepath.Join(first, "keep.txt")); err != nil || string(data) != "keep" {
		t.Fatalf("existing folder was modified: %q err=%v", data, err)
	}
}

func TestPDFCompareToolPlanValidationErrors(t *testing.T) {
	pdfCompareInstallFakeBins(t, "pdftotext", "pdftoppm")
	dir, base, revised := pdfComparePairFiles(t, 1)

	encrypted := filepath.Join(dir, "encrypted.pdf")
	encryptPDFForTool(t, base, encrypted, "user-pass", "owner-pass")
	malformed := filepath.Join(dir, "malformed.pdf")
	if err := os.WriteFile(malformed, []byte("not a pdf"), 0o644); err != nil {
		t.Fatalf("write malformed PDF: %v", err)
	}

	tool := NewPDFCompareTool()
	cases := []struct {
		name     string
		request  models.JobRequest
		wantCode string
		wantSub  string
	}{
		{
			name:     "one input",
			request:  pdfCompareRequest([]string{base}, "single", "", nil),
			wantCode: engine.ErrorCodeCompareInputCount,
			wantSub:  "exactly 2",
		},
		{
			name:     "three inputs",
			request:  pdfCompareRequest([]string{base, revised, base}, "single", "", nil),
			wantCode: engine.ErrorCodeCompareInputCount,
		},
		{
			name:     "batch mode",
			request:  pdfCompareRequest([]string{base, revised}, "batch", "", nil),
			wantCode: engine.ErrorCodeValidation,
		},
		{
			name:     "invalid mode option",
			request:  pdfCompareRequest([]string{base, revised}, "single", "", map[string]any{"mode": "pixels"}),
			wantCode: engine.ErrorCodeCompareModeInvalid,
		},
		{
			name:     "non-string mode option",
			request:  pdfCompareRequest([]string{base, revised}, "single", "", map[string]any{"mode": 1}),
			wantCode: engine.ErrorCodeCompareModeInvalid,
		},
		{
			name:     "dpi wrong type",
			request:  pdfCompareRequest([]string{base, revised}, "single", "", map[string]any{"visualDpi": "fast"}),
			wantCode: engine.ErrorCodeCompareDPIInvalid,
		},
		{
			name:     "dpi low",
			request:  pdfCompareRequest([]string{base, revised}, "single", "", map[string]any{"visualDpi": 20}),
			wantCode: engine.ErrorCodeCompareDPIInvalid,
		},
		{
			name:     "dpi high",
			request:  pdfCompareRequest([]string{base, revised}, "single", "", map[string]any{"visualDpi": 500}),
			wantCode: engine.ErrorCodeCompareDPIInvalid,
		},
		{
			name:     "threshold wrong type",
			request:  pdfCompareRequest([]string{base, revised}, "single", "", map[string]any{"threshold": "high"}),
			wantCode: engine.ErrorCodeCompareThresholdInvalid,
		},
		{
			name:     "threshold low",
			request:  pdfCompareRequest([]string{base, revised}, "single", "", map[string]any{"threshold": -1}),
			wantCode: engine.ErrorCodeCompareThresholdInvalid,
		},
		{
			name:     "threshold high",
			request:  pdfCompareRequest([]string{base, revised}, "single", "", map[string]any{"threshold": 300}),
			wantCode: engine.ErrorCodeCompareThresholdInvalid,
		},
		{
			name:     "ignore whitespace wrong type",
			request:  pdfCompareRequest([]string{base, revised}, "single", "", map[string]any{"ignoreWhitespace": "yes"}),
			wantCode: engine.ErrorCodeCompareOptionInvalid,
		},
		{
			name:     "unknown option",
			request:  pdfCompareRequest([]string{base, revised}, "single", "", map[string]any{"pages": "1-2"}),
			wantCode: engine.ErrorCodeCompareOptionInvalid,
			wantSub:  "pages",
		},
		{
			name:     "encrypted input",
			request:  pdfCompareRequest([]string{base, encrypted}, "single", "", nil),
			wantCode: engine.ErrorCodeCompareEncrypted,
		},
		{
			name:     "malformed input",
			request:  pdfCompareRequest([]string{base, malformed}, "single", "", nil),
			wantCode: engine.ErrorCodeCompareInputInvalid,
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			_, planErr := tool.Plan(context.Background(), tc.request)
			if planErr == nil {
				t.Fatal("expected a plan error")
			}
			if planErr.DetailCode != tc.wantCode {
				t.Fatalf("detail code = %q, want %q (%+v)", planErr.DetailCode, tc.wantCode, planErr)
			}
			if tc.wantSub != "" && !strings.Contains(planErr.Message, tc.wantSub) {
				t.Fatalf("message = %q, want substring %q", planErr.Message, tc.wantSub)
			}
		})
	}
}

func TestPDFCompareToolMissingRuntimeIsTyped(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("fake poppler scripts require a POSIX shell path")
	}
	_, base, revised := pdfComparePairFiles(t, 1)

	t.Run("text mode missing pdftotext", func(t *testing.T) {
		t.Setenv("PATH", t.TempDir())
		_, planErr := NewPDFCompareTool().Plan(context.Background(), pdfCompareRequest([]string{base, revised}, "single", "", map[string]any{"mode": "text"}))
		if planErr == nil || planErr.DetailCode != engine.ErrorCodeComparePDFToTextMissing {
			t.Fatalf("plan error = %+v, want %s", planErr, engine.ErrorCodeComparePDFToTextMissing)
		}
		if planErr.Code != models.ErrorCodeRuntimeDepMissing {
			t.Fatalf("canonical code = %q, want %q", planErr.Code, models.ErrorCodeRuntimeDepMissing)
		}
	})

	t.Run("visual mode missing pdftoppm", func(t *testing.T) {
		t.Setenv("PATH", t.TempDir())
		_, planErr := NewPDFCompareTool().Plan(context.Background(), pdfCompareRequest([]string{base, revised}, "single", "", map[string]any{"mode": "visual"}))
		if planErr == nil || planErr.DetailCode != engine.ErrorCodeComparePDFToPPMissing {
			t.Fatalf("plan error = %+v, want %s", planErr, engine.ErrorCodeComparePDFToPPMissing)
		}
	})

	t.Run("both with only pdftotext present", func(t *testing.T) {
		binDir := t.TempDir()
		pdfCompareWriteFakeBin(t, binDir, "pdftotext")
		t.Setenv("PATH", binDir)
		_, planErr := NewPDFCompareTool().Plan(context.Background(), pdfCompareRequest([]string{base, revised}, "single", "", map[string]any{"mode": "both"}))
		if planErr == nil || planErr.DetailCode != engine.ErrorCodeComparePDFToPPMissing {
			t.Fatalf("plan error = %+v, want %s", planErr, engine.ErrorCodeComparePDFToPPMissing)
		}
	})
}

func TestPDFCompareToolRuntimeState(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("fake poppler scripts require a POSIX shell path")
	}
	pdfCompareInstallFakeBins(t, "pdftotext", "pdftoppm")
	state := NewPDFCompareTool().RuntimeState(context.Background())
	if !state.Healthy || state.Status != "enabled" {
		t.Fatalf("healthy state = %+v", state)
	}

	t.Setenv("PATH", t.TempDir())
	missing := NewPDFCompareTool().RuntimeState(context.Background())
	if missing.Healthy || missing.Status != "degraded" || !strings.Contains(missing.Reason, "pdftotext") {
		t.Fatalf("missing state = %+v", missing)
	}
}

func TestPDFCompareToolExecutePlanStagesPublishesAndVerifies(t *testing.T) {
	pdfCompareInstallFakeBins(t, "pdftotext", "pdftoppm")
	dir, base, revised := pdfComparePairFiles(t, 2)

	runner := &pdfCompareStubRunner{
		text: func(input string, page int) (string, error) {
			if page == 1 {
				if strings.Contains(filepath.Base(input), "original") {
					return "line one\nline two\n", nil
				}
				return "line one changed\nline two\n", nil
			}
			return fmt.Sprintf("page %d\n", page), nil
		},
		render: func(input string, page, dpi int, prefix string) error {
			isBase := strings.Contains(filepath.Base(input), "original")
			switch page {
			case 1:
				pdfCompareWritePNG(t, prefix+".png", 80, 80, pdfCompareBlock(80, 80, image.Rect(5, 5, 25, 25), 20, 40, 200))
			case 2:
				if isBase {
					pdfCompareWritePNG(t, prefix+".png", 80, 80, pdfCompareSolid(255, 255, 255))
				} else {
					pdfCompareWritePNG(t, prefix+".png", 80, 80, pdfCompareBlock(80, 80, image.Rect(10, 10, 30, 30), 220, 30, 30))
				}
			}
			return nil
		},
	}

	tool := NewPDFCompareToolWithRunner(runner)
	request := pdfCompareRequest([]string{base, revised}, "single", "", map[string]any{
		"mode":      "both",
		"visualDpi": 72,
		"threshold": 20,
	})
	plan, planErr := tool.Plan(context.Background(), request)
	if planErr != nil {
		t.Fatalf("plan: %v", planErr)
	}

	var progress []models.JobProgress
	items, execErr := tool.ExecutePlan(context.Background(), request, plan, func(update models.JobProgress) {
		progress = append(progress, update)
	})
	if execErr != nil {
		t.Fatalf("execute: %v", execErr)
	}
	if len(items) != 1 || !items[0].Success {
		t.Fatalf("items = %+v", items)
	}
	item := items[0]
	outputDir := filepath.Join(dir, "original_compare")
	if item.OutputPath != outputDir {
		t.Fatalf("output path = %q, want %q", item.OutputPath, outputDir)
	}
	if len(item.Outputs) != 2 || item.OutputCount != 2 {
		t.Fatalf("outputs = %v count=%d, want report + 1 diff PNG", item.Outputs, item.OutputCount)
	}
	reportPath := filepath.Join(outputDir, "report.json")
	if item.Outputs[0] != reportPath {
		t.Fatalf("first output = %q, want %q", item.Outputs[0], reportPath)
	}
	for _, output := range item.Outputs {
		info, statErr := os.Stat(output)
		if statErr != nil || !info.Mode().IsRegular() || info.Size() == 0 {
			t.Fatalf("output %q missing or empty: %v", output, statErr)
		}
	}

	reportData, err := os.ReadFile(reportPath)
	if err != nil {
		t.Fatalf("read report: %v", err)
	}
	var report engine.CompareReport
	if err := json.Unmarshal(reportData, &report); err != nil {
		t.Fatalf("parse report: %v", err)
	}
	if report.Base.Name != "original.pdf" || report.Revised.Name != "revised.pdf" {
		t.Fatalf("report inputs = %+v / %+v", report.Base, report.Revised)
	}
	if report.Summary.TextChangedPages != 1 || report.Summary.VisualChangedPages != 1 || report.Summary.DiffImages != 1 {
		t.Fatalf("summary = %+v", report.Summary)
	}

	if len(progress) != 2 {
		t.Fatalf("progress = %+v, want one update per page", progress)
	}
	for index, update := range progress {
		if update.Current != index+1 || update.Total != 2 || update.Stage != "comparing" {
			t.Fatalf("progress[%d] = %+v", index, update)
		}
	}

	summary, ok := item.Details["summary"].(engine.CompareSummary)
	if !ok || summary.DiffImages != 1 {
		t.Fatalf("details summary = %#v", item.Details["summary"])
	}
	if item.Details["reportPath"] != reportPath || item.Details["outputPath"] != outputDir || item.Details["diffImages"] != 1 {
		t.Fatalf("details = %+v", item.Details)
	}
	pages, ok := item.Details["pages"].([]engine.ComparePage)
	if !ok || len(pages) != 2 {
		t.Fatalf("details pages = %#v", item.Details["pages"])
	}
	if len(runner.callNames()) == 0 {
		t.Fatal("runner was not invoked")
	}

	verification := verify.VerifyPaths(item.Outputs)
	if !verification.Success {
		t.Fatalf("verification failed: %s warnings=%v outputs=%+v", verification.Message, verification.Warnings, verification.Outputs)
	}

	entries, readErr := os.ReadDir(dir)
	if readErr != nil {
		t.Fatalf("read output parent: %v", readErr)
	}
	for _, entry := range entries {
		if strings.HasPrefix(entry.Name(), ".fileforge-compare-") {
			t.Fatalf("staging folder leaked: %s", entry.Name())
		}
	}
}

func TestPDFCompareToolNeverOverwritesExistingOutput(t *testing.T) {
	pdfCompareInstallFakeBins(t, "pdftotext", "pdftoppm")
	dir, base, revised := pdfComparePairFiles(t, 1)
	runner := &pdfCompareStubRunner{
		text: func(input string, page int) (string, error) { return "same\n", nil },
		render: func(input string, page, dpi int, prefix string) error {
			pdfCompareWritePNG(t, prefix+".png", 20, 20, pdfCompareSolid(255, 255, 255))
			return nil
		},
	}
	tool := NewPDFCompareToolWithRunner(runner)
	request := pdfCompareRequest([]string{base, revised}, "single", "", map[string]any{"mode": "both", "visualDpi": 72})
	plan, planErr := tool.Plan(context.Background(), request)
	if planErr != nil {
		t.Fatalf("plan: %v", planErr)
	}

	// Simulate a race: the planned folder appears before execution publishes.
	existing := plan.Outputs[0].OutputPath
	if err := os.Mkdir(existing, 0o755); err != nil {
		t.Fatalf("create race folder: %v", err)
	}
	marker := filepath.Join(existing, "marker.txt")
	if err := os.WriteFile(marker, []byte("keep"), 0o644); err != nil {
		t.Fatalf("write marker: %v", err)
	}

	items, execErr := tool.ExecutePlan(context.Background(), request, plan, nil)
	if execErr == nil {
		t.Fatal("expected publish failure when the output folder already exists")
	}
	if execErr.DetailCode != engine.ErrorCodeOutputAlreadyExists {
		t.Fatalf("error code = %q, want %q", execErr.DetailCode, engine.ErrorCodeOutputAlreadyExists)
	}
	if len(items) != 1 || items[0].Success {
		t.Fatalf("items = %+v, want one failed item", items)
	}
	if data, err := os.ReadFile(marker); err != nil || string(data) != "keep" {
		t.Fatalf("existing folder was modified: %q err=%v", data, err)
	}

	// After removing the blocker, a fresh plan resolves the next free suffix
	// and publishing into it leaves the existing folder untouched.
	if err := os.Remove(marker); err != nil {
		t.Fatalf("remove marker: %v", err)
	}
	secondPlan, secondErr := tool.Plan(context.Background(), request)
	if secondErr != nil {
		t.Fatalf("second plan: %v", secondErr)
	}
	if secondPlan.Outputs[0].OutputPath != filepath.Join(dir, "original_compare-2") {
		t.Fatalf("second planned output = %q", secondPlan.Outputs[0].OutputPath)
	}
	secondItems, secondExecErr := tool.ExecutePlan(context.Background(), request, secondPlan, nil)
	if secondExecErr != nil || len(secondItems) != 1 || !secondItems[0].Success {
		t.Fatalf("second execute = items=%+v err=%v", secondItems, secondExecErr)
	}
	if _, err := os.Stat(filepath.Join(dir, "original_compare-2", "report.json")); err != nil {
		t.Fatalf("second output report missing: %v", err)
	}
	entries, _ := os.ReadDir(dir)
	for _, entry := range entries {
		if strings.HasPrefix(entry.Name(), ".fileforge-compare-") {
			t.Fatalf("staging folder leaked: %s", entry.Name())
		}
	}
}

func TestPDFCompareToolCancellation(t *testing.T) {
	pdfCompareInstallFakeBins(t, "pdftotext", "pdftoppm")
	dir, base, revised := pdfComparePairFiles(t, 1)
	runner := &pdfCompareStubRunner{
		text: func(input string, page int) (string, error) { return "same\n", nil },
		render: func(input string, page, dpi int, prefix string) error {
			pdfCompareWritePNG(t, prefix+".png", 20, 20, pdfCompareSolid(255, 255, 255))
			return nil
		},
	}
	tool := NewPDFCompareToolWithRunner(runner)
	request := pdfCompareRequest([]string{base, revised}, "single", "", map[string]any{"mode": "text"})
	plan, planErr := tool.Plan(context.Background(), request)
	if planErr != nil {
		t.Fatalf("plan: %v", planErr)
	}

	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	items, execErr := tool.ExecutePlan(ctx, request, plan, nil)
	if execErr == nil || execErr.Code != "CANCELED" {
		t.Fatalf("error = %+v, want CANCELED", execErr)
	}
	if len(items) != 1 || items[0].Success {
		t.Fatalf("items = %+v", items)
	}
	plannedPath := filepath.Join(dir, "original_compare")
	if _, statErr := os.Stat(plannedPath); !errors.Is(statErr, os.ErrNotExist) {
		t.Fatalf("canceled execution created output (stat err = %v)", statErr)
	}
	entries, _ := os.ReadDir(dir)
	for _, entry := range entries {
		if strings.HasPrefix(entry.Name(), ".fileforge-compare-") {
			t.Fatalf("staging folder leaked after cancel: %s", entry.Name())
		}
	}
}

func TestPDFCompareToolExecuteSingleMissingResultAndPlanError(t *testing.T) {
	pdfCompareInstallFakeBins(t, "pdftotext", "pdftoppm")
	_, base, revised := pdfComparePairFiles(t, 1)
	tool := NewPDFCompareToolWithRunner(&pdfCompareStubRunner{
		text: func(input string, page int) (string, error) { return "same\n", nil },
	})

	item, jobErr := tool.ExecuteSingle(context.Background(), pdfCompareRequest([]string{base}, "single", "", nil))
	if jobErr == nil || jobErr.DetailCode != engine.ErrorCodeCompareInputCount {
		t.Fatalf("single error = %+v, want %s", jobErr, engine.ErrorCodeCompareInputCount)
	}
	if item.Success {
		t.Fatalf("item = %+v, want failure", item)
	}

	item, jobErr = tool.ExecuteSingle(context.Background(), pdfCompareRequest([]string{base, revised}, "single", "", map[string]any{"mode": "text"}))
	if jobErr != nil || !item.Success {
		t.Fatalf("single success = item=%+v err=%v", item, jobErr)
	}
}
