package pdf

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"fileforge-desktop/internal/models"
	"fileforge-desktop/internal/pdf/engine"

	"github.com/IvanDec0/go-pdfgen/pdfedit"
)

func pageLabelsTestRequest(inputs []string, mode string, options map[string]any) models.JobRequest {
	return models.JobRequest{
		ToolID:     ToolIDPDFPageLabels,
		Mode:       mode,
		InputPaths: inputs,
		Options:    options,
	}
}

func pageLabelsReadOutput(t *testing.T, path string) []pdfedit.PageLabelRange {
	t.Helper()
	doc, err := pdfedit.OpenFile(path)
	if err != nil {
		t.Fatalf("open output %s: %v", filepath.Base(path), err)
	}
	labels, err := doc.PageLabels()
	if err != nil {
		t.Fatalf("read page labels of %s: %v", filepath.Base(path), err)
	}
	return labels
}

func pageLabelsWritePreLabeledPDF(t *testing.T, path string, pages int) {
	t.Helper()
	writeBlankPDFForTool(t, path, pages)
	doc, err := pdfedit.OpenFile(path)
	if err != nil {
		t.Fatalf("open pre-labeled fixture: %v", err)
	}
	if err := doc.SetPageLabels([]pdfedit.PageLabelRange{
		{StartPage: 0, Style: pdfedit.PageLabelStyleRomanLower, StartNumber: 1},
		{StartPage: 1, Style: pdfedit.PageLabelStyleDecimal, Prefix: "old-", StartNumber: 1},
	}); err != nil {
		t.Fatalf("set pre-existing labels: %v", err)
	}
	if err := doc.Save(path, pdfedit.SaveOptions{}); err != nil {
		t.Fatalf("save pre-labeled fixture: %v", err)
	}
}

func TestPageLabelsToolManifest(t *testing.T) {
	manifest := NewPageLabelsTool().Manifest()
	if manifest.ToolID != ToolIDPDFPageLabels || manifest.Domain != "pdf" {
		t.Fatalf("unexpected manifest: %+v", manifest)
	}
	if !manifest.SupportsSingle || manifest.SupportsBatch {
		t.Fatal("expected page labels to be single-job only")
	}
	if len(manifest.InputExtensions) != 1 || manifest.InputExtensions[0] != "pdf" {
		t.Fatalf("input extensions = %v", manifest.InputExtensions)
	}
	if len(manifest.OutputExtensions) != 1 || manifest.OutputExtensions[0] != "pdf" {
		t.Fatalf("output extensions = %v", manifest.OutputExtensions)
	}
	if manifest.MaxWorkers != 1 {
		t.Fatalf("max workers = %d, want 1", manifest.MaxWorkers)
	}
}

func TestPageLabelsToolPlanResolvesOutputAndCanonicalRanges(t *testing.T) {
	dir := t.TempDir()
	input := filepath.Join(dir, "doc.pdf")
	writeBlankPDFForTool(t, input, 4)

	tool := NewPageLabelsTool()
	plan, planErr := tool.Plan(context.Background(), pageLabelsTestRequest([]string{input}, "single", map[string]any{
		"ranges": `[{"startPage":1,"style":"r","prefix":"","startNumber":1},{"startPage":3,"style":"D","prefix":"Page ","startNumber":0}]`,
	}))
	if planErr != nil {
		t.Fatalf("plan: %v", planErr)
	}
	want := filepath.Join(dir, "doc_labels.pdf")
	if !plan.Success || len(plan.Outputs) != 1 || plan.Outputs[0].OutputPath != want {
		t.Fatalf("plan outputs = %+v, want %q", plan.Outputs, want)
	}
	if plan.Outputs[0].OutputKind != pageOpOutputKindFile || plan.Outputs[0].OutputCount != 1 {
		t.Fatalf("planned output = %+v", plan.Outputs[0])
	}
	if _, statErr := os.Stat(want); !errors.Is(statErr, os.ErrNotExist) {
		t.Fatalf("plan must not create output (stat err = %v)", statErr)
	}
	if plan.EffectiveOptions["mode"] != engine.PageLabelsModeSet {
		t.Fatalf("effective mode = %v", plan.EffectiveOptions["mode"])
	}
	wantRanges := `[{"startPage":1,"style":"r","prefix":"","startNumber":1},{"startPage":3,"style":"D","prefix":"Page ","startNumber":1}]`
	if plan.EffectiveOptions["ranges"] != wantRanges {
		t.Fatalf("effective ranges = %v, want %s", plan.EffectiveOptions["ranges"], wantRanges)
	}
	if !strings.Contains(strings.Join(plan.Warnings, "\n"), "viewers display") {
		t.Fatalf("plan warnings = %v, want label scope notice", plan.Warnings)
	}
}

func TestPageLabelsToolPlanClearMode(t *testing.T) {
	dir := t.TempDir()
	input := filepath.Join(dir, "doc.pdf")
	writeBlankPDFForTool(t, input, 2)

	tool := NewPageLabelsTool()
	for _, ranges := range []any{nil, "", "[]", "  []  "} {
		options := map[string]any{"mode": "clear"}
		if ranges != nil {
			options["ranges"] = ranges
		}
		plan, planErr := tool.Plan(context.Background(), pageLabelsTestRequest([]string{input}, "single", options))
		if planErr != nil {
			t.Fatalf("clear plan ranges=%v: %v", ranges, planErr)
		}
		if !plan.Success || plan.EffectiveOptions["mode"] != engine.PageLabelsModeClear || plan.EffectiveOptions["ranges"] != "" {
			t.Fatalf("clear plan = %+v", plan)
		}
		if !strings.Contains(plan.Message, "clear") {
			t.Fatalf("clear message = %q", plan.Message)
		}
	}
}

func TestPageLabelsToolPlanCollisionSafe(t *testing.T) {
	dir := t.TempDir()
	input := filepath.Join(dir, "doc.pdf")
	writeBlankPDFForTool(t, input, 2)
	existing := filepath.Join(dir, "doc_labels.pdf")
	if err := os.WriteFile(existing, []byte("keep"), 0o644); err != nil {
		t.Fatalf("create collision: %v", err)
	}

	plan, planErr := NewPageLabelsTool().Plan(context.Background(), pageLabelsTestRequest([]string{input}, "single", map[string]any{
		"mode":   "clear",
		"ranges": "[]",
	}))
	if planErr != nil {
		t.Fatalf("plan: %v", planErr)
	}
	want := filepath.Join(dir, "doc_labels-2.pdf")
	if plan.Outputs[0].OutputPath != want {
		t.Fatalf("planned output = %q, want %q", plan.Outputs[0].OutputPath, want)
	}
	if !plan.Outputs[0].Adjusted || len(plan.Warnings) == 0 {
		t.Fatalf("expected adjusted warning: %+v", plan.Outputs[0])
	}
	if data, err := os.ReadFile(existing); err != nil || string(data) != "keep" {
		t.Fatalf("existing file modified: %q err=%v", data, err)
	}
}

func TestPageLabelsToolPlanValidationErrors(t *testing.T) {
	dir := t.TempDir()
	input := filepath.Join(dir, "doc.pdf")
	writeBlankPDFForTool(t, input, 4)
	encrypted := filepath.Join(dir, "encrypted.pdf")
	encryptPDFForTool(t, input, encrypted, "user-pass", "owner-pass")
	malformed := filepath.Join(dir, "malformed.pdf")
	if err := os.WriteFile(malformed, []byte("not a pdf"), 0o644); err != nil {
		t.Fatalf("write malformed PDF: %v", err)
	}
	notPDF := filepath.Join(dir, "notes.txt")
	if err := os.WriteFile(notPDF, []byte("hello"), 0o644); err != nil {
		t.Fatalf("write non-PDF: %v", err)
	}
	notDir := filepath.Join(dir, "not-a-dir")
	if err := os.WriteFile(notDir, []byte("x"), 0o644); err != nil {
		t.Fatalf("write file: %v", err)
	}

	var many strings.Builder
	many.WriteString("[")
	for index := 0; index < engine.PageLabelsMaxRanges+1; index++ {
		if index > 0 {
			many.WriteString(",")
		}
		many.WriteString(`{"startPage":1,"style":"D"}`)
	}
	many.WriteString("]")
	tooLarge := `[{"startPage":1,"style":"D","prefix":"` + strings.Repeat("a", engine.PageLabelsMaxRangesBytes) + `"}]`

	tool := NewPageLabelsTool()
	cases := []struct {
		name     string
		request  models.JobRequest
		wantCode string
		wantSub  string
	}{
		{
			name:     "request batch mode",
			request:  pageLabelsTestRequest([]string{input}, "batch", map[string]any{"mode": "clear"}),
			wantCode: engine.ErrorCodePageLabelsInvalidOptions,
		},
		{
			name:     "zero inputs",
			request:  pageLabelsTestRequest(nil, "single", map[string]any{"mode": "clear"}),
			wantCode: engine.ErrorCodePageLabelsInvalidInput,
			wantSub:  "exactly 1",
		},
		{
			name:     "two inputs",
			request:  pageLabelsTestRequest([]string{input, input}, "single", map[string]any{"mode": "clear"}),
			wantCode: engine.ErrorCodePageLabelsInvalidInput,
		},
		{
			name:     "unknown option",
			request:  pageLabelsTestRequest([]string{input}, "single", map[string]any{"mode": "clear", "password": "x"}),
			wantCode: engine.ErrorCodePageLabelsInvalidOptions,
			wantSub:  "password",
		},
		{
			name:     "mode wrong type",
			request:  pageLabelsTestRequest([]string{input}, "single", map[string]any{"mode": 1}),
			wantCode: engine.ErrorCodePageLabelsInvalidOptions,
		},
		{
			name:     "mode invalid",
			request:  pageLabelsTestRequest([]string{input}, "single", map[string]any{"mode": "delete"}),
			wantCode: engine.ErrorCodePageLabelsInvalidOptions,
		},
		{
			name:     "ranges wrong type",
			request:  pageLabelsTestRequest([]string{input}, "single", map[string]any{"ranges": []any{}}),
			wantCode: engine.ErrorCodePageLabelsInvalidOptions,
		},
		{
			name:     "ranges malformed JSON",
			request:  pageLabelsTestRequest([]string{input}, "single", map[string]any{"ranges": "[{"}),
			wantCode: engine.ErrorCodePageLabelsInvalidRanges,
		},
		{
			name:     "ranges not array",
			request:  pageLabelsTestRequest([]string{input}, "single", map[string]any{"ranges": `{"startPage":1,"style":"D"}`}),
			wantCode: engine.ErrorCodePageLabelsInvalidRanges,
		},
		{
			name:     "ranges unknown field",
			request:  pageLabelsTestRequest([]string{input}, "single", map[string]any{"ranges": `[{"startPage":1,"style":"D","extra":true}]`}),
			wantCode: engine.ErrorCodePageLabelsInvalidRanges,
		},
		{
			name:     "set with empty ranges",
			request:  pageLabelsTestRequest([]string{input}, "single", map[string]any{"mode": "set"}),
			wantCode: engine.ErrorCodePageLabelsInvalidRanges,
		},
		{
			name:     "set with empty array",
			request:  pageLabelsTestRequest([]string{input}, "single", map[string]any{"mode": "set", "ranges": "[]"}),
			wantCode: engine.ErrorCodePageLabelsInvalidRanges,
		},
		{
			name:     "clear with non-empty ranges",
			request:  pageLabelsTestRequest([]string{input}, "single", map[string]any{"mode": "clear", "ranges": `[{"startPage":1,"style":"D"}]`}),
			wantCode: engine.ErrorCodePageLabelsInvalidRanges,
		},
		{
			name:     "too many ranges",
			request:  pageLabelsTestRequest([]string{input}, "single", map[string]any{"ranges": many.String()}),
			wantCode: engine.ErrorCodePageLabelsInvalidRanges,
			wantSub:  "at most",
		},
		{
			name:     "ranges too large",
			request:  pageLabelsTestRequest([]string{input}, "single", map[string]any{"ranges": tooLarge}),
			wantCode: engine.ErrorCodePageLabelsInvalidRanges,
			wantSub:  "too large",
		},
		{
			name:     "startPage zero",
			request:  pageLabelsTestRequest([]string{input}, "single", map[string]any{"ranges": `[{"startPage":0,"style":"D"}]`}),
			wantCode: engine.ErrorCodePageLabelsInvalidRanges,
		},
		{
			name:     "duplicate startPage",
			request:  pageLabelsTestRequest([]string{input}, "single", map[string]any{"ranges": `[{"startPage":1,"style":"D"},{"startPage":1,"style":"r"}]`}),
			wantCode: engine.ErrorCodePageLabelsInvalidRanges,
		},
		{
			name:     "unsorted startPage",
			request:  pageLabelsTestRequest([]string{input}, "single", map[string]any{"ranges": `[{"startPage":2,"style":"D"},{"startPage":1,"style":"r"}]`}),
			wantCode: engine.ErrorCodePageLabelsInvalidRanges,
		},
		{
			name:     "invalid style",
			request:  pageLabelsTestRequest([]string{input}, "single", map[string]any{"ranges": `[{"startPage":1,"style":"B"}]`}),
			wantCode: engine.ErrorCodePageLabelsInvalidRanges,
			wantSub:  "style",
		},
		{
			name:     "style and prefix empty",
			request:  pageLabelsTestRequest([]string{input}, "single", map[string]any{"ranges": `[{"startPage":1,"style":"","prefix":""}]`}),
			wantCode: engine.ErrorCodePageLabelsInvalidRanges,
		},
		{
			name:     "negative startNumber",
			request:  pageLabelsTestRequest([]string{input}, "single", map[string]any{"ranges": `[{"startPage":1,"style":"D","startNumber":-1}]`}),
			wantCode: engine.ErrorCodePageLabelsInvalidRanges,
		},
		{
			name:     "startPage beyond page count",
			request:  pageLabelsTestRequest([]string{input}, "single", map[string]any{"ranges": `[{"startPage":5,"style":"D"}]`}),
			wantCode: engine.ErrorCodePageLabelsPageOutOfBounds,
		},
		{
			name:     "encrypted input",
			request:  pageLabelsTestRequest([]string{encrypted}, "single", map[string]any{"mode": "clear"}),
			wantCode: engine.ErrorCodePageLabelsEncrypted,
		},
		{
			name:     "malformed PDF",
			request:  pageLabelsTestRequest([]string{malformed}, "single", map[string]any{"mode": "clear"}),
			wantCode: engine.ErrorCodePageLabelsInvalidInput,
		},
		{
			name:     "missing PDF",
			request:  pageLabelsTestRequest([]string{filepath.Join(dir, "missing.pdf")}, "single", map[string]any{"mode": "clear"}),
			wantCode: engine.ErrorCodePageLabelsInvalidInput,
		},
		{
			name:     "non-PDF extension",
			request:  pageLabelsTestRequest([]string{notPDF}, "single", map[string]any{"mode": "clear"}),
			wantCode: engine.ErrorCodePageLabelsInvalidInput,
		},
		{
			name: "output dir not a folder",
			request: func() models.JobRequest {
				req := pageLabelsTestRequest([]string{input}, "single", map[string]any{"mode": "clear"})
				req.OutputDir = notDir
				return req
			}(),
			wantCode: engine.ErrorCodePageLabelsOutputDirInvalid,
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

func TestPageLabelsToolExecuteSingleRange(t *testing.T) {
	dir := t.TempDir()
	input := filepath.Join(dir, "doc.pdf")
	writeBlankPDFForTool(t, input, 3)
	before := fileSHA256(t, input)

	item, execErr := NewPageLabelsTool().ExecuteSingle(context.Background(), pageLabelsTestRequest([]string{input}, "single", map[string]any{
		"ranges": `[{"startPage":1,"style":"D","prefix":"Page ","startNumber":5}]`,
	}))
	if execErr != nil {
		t.Fatalf("execute: %v", execErr)
	}
	wantOutput := filepath.Join(dir, "doc_labels.pdf")
	if !item.Success || item.OutputPath != wantOutput || item.OutputCount != 1 {
		t.Fatalf("item = %+v", item)
	}
	if len(item.Outputs) != 1 || item.Outputs[0] != wantOutput {
		t.Fatalf("outputs = %v", item.Outputs)
	}
	if item.Details["mode"] != engine.PageLabelsModeSet || item.Details["pageCount"] != 3 || item.Details["rangeCount"] != 1 {
		t.Fatalf("details = %+v", item.Details)
	}
	ranges, ok := item.Details["ranges"].([]engine.PageLabelsRange)
	if !ok || len(ranges) != 1 || ranges[0] != (engine.PageLabelsRange{StartPage: 1, Style: "D", Prefix: "Page ", StartNumber: 5}) {
		t.Fatalf("details ranges = %#v", item.Details["ranges"])
	}
	if after := fileSHA256(t, input); after != before {
		t.Fatalf("input changed: %s -> %s", before, after)
	}
	got := pageLabelsReadOutput(t, wantOutput)
	want := []pdfedit.PageLabelRange{{StartPage: 0, Style: pdfedit.PageLabelStyleDecimal, Prefix: "Page ", StartNumber: 5}}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("labels = %+v, want %+v", got, want)
	}
	if !strings.Contains(item.Message, "Page labels set") {
		t.Fatalf("message = %q", item.Message)
	}
	validatePDFForTool(t, wantOutput)
	entries, _ := os.ReadDir(dir)
	for _, entry := range entries {
		if strings.HasPrefix(entry.Name(), ".fileforge-page-labels-") {
			t.Fatalf("staging file leaked: %s", entry.Name())
		}
	}
}

func TestPageLabelsToolExecuteMultiRangeStyles(t *testing.T) {
	dir := t.TempDir()
	input := filepath.Join(dir, "book.pdf")
	writeBlankPDFForTool(t, input, 8)

	item, execErr := NewPageLabelsTool().ExecuteSingle(context.Background(), pageLabelsTestRequest([]string{input}, "single", map[string]any{
		"mode":   "set",
		"ranges": `[{"startPage":1,"style":"r","startNumber":1},{"startPage":3,"style":"D","prefix":"p-","startNumber":0},{"startPage":5,"prefix":"Cover "},{"startPage":7,"style":"A","startNumber":2}]`,
	}))
	if execErr != nil {
		t.Fatalf("execute: %v", execErr)
	}
	wantOutput := filepath.Join(dir, "book_labels.pdf")
	if item.OutputPath != wantOutput {
		t.Fatalf("output = %q, want %q", item.OutputPath, wantOutput)
	}
	got := pageLabelsReadOutput(t, wantOutput)
	want := []pdfedit.PageLabelRange{
		{StartPage: 0, Style: pdfedit.PageLabelStyleRomanLower, StartNumber: 1},
		{StartPage: 2, Style: pdfedit.PageLabelStyleDecimal, Prefix: "p-", StartNumber: 1},
		{StartPage: 4, Style: "", Prefix: "Cover ", StartNumber: 1},
		{StartPage: 6, Style: pdfedit.PageLabelStyleAlphaUpper, StartNumber: 2},
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("labels = %+v, want %+v", got, want)
	}
	if item.Details["rangeCount"] != 4 {
		t.Fatalf("details rangeCount = %v", item.Details["rangeCount"])
	}
	validatePDFForTool(t, wantOutput)
}

func TestPageLabelsToolExecuteClear(t *testing.T) {
	dir := t.TempDir()
	input := filepath.Join(dir, "doc.pdf")
	pageLabelsWritePreLabeledPDF(t, input, 3)
	before := fileSHA256(t, input)
	if len(pageLabelsReadOutput(t, input)) != 2 {
		t.Fatal("fixture must start with page labels")
	}

	item, execErr := NewPageLabelsTool().ExecuteSingle(context.Background(), pageLabelsTestRequest([]string{input}, "single", map[string]any{
		"mode":   "clear",
		"ranges": "[]",
	}))
	if execErr != nil {
		t.Fatalf("execute clear: %v", execErr)
	}
	wantOutput := filepath.Join(dir, "doc_labels.pdf")
	if item.OutputPath != wantOutput || !item.Success {
		t.Fatalf("item = %+v", item)
	}
	if got := pageLabelsReadOutput(t, wantOutput); len(got) != 0 {
		t.Fatalf("labels after clear = %+v, want none", got)
	}
	if item.Details["mode"] != engine.PageLabelsModeClear || item.Details["rangeCount"] != 0 {
		t.Fatalf("details = %+v", item.Details)
	}
	if after := fileSHA256(t, input); after != before {
		t.Fatalf("input changed: %s -> %s", before, after)
	}
	if !strings.Contains(item.Message, "cleared") {
		t.Fatalf("message = %q", item.Message)
	}
	validatePDFForTool(t, wantOutput)
}

func TestPageLabelsToolNeverOverwritesExistingOutput(t *testing.T) {
	dir := t.TempDir()
	input := filepath.Join(dir, "doc.pdf")
	writeBlankPDFForTool(t, input, 2)

	tool := NewPageLabelsTool()
	request := pageLabelsTestRequest([]string{input}, "single", map[string]any{
		"mode":   "clear",
		"ranges": "[]",
	})
	plan, planErr := tool.Plan(context.Background(), request)
	if planErr != nil {
		t.Fatalf("plan: %v", planErr)
	}
	existing := plan.Outputs[0].OutputPath
	marker := []byte("keep")
	if err := os.WriteFile(existing, marker, 0o644); err != nil {
		t.Fatalf("create race output: %v", err)
	}

	items, execErr := tool.ExecutePlan(context.Background(), request, plan, nil)
	if execErr == nil || execErr.DetailCode != engine.ErrorCodePageLabelsOutputExists {
		t.Fatalf("error = %+v, want %s", execErr, engine.ErrorCodePageLabelsOutputExists)
	}
	if len(items) != 1 || items[0].Success {
		t.Fatalf("items = %+v, want one failed item", items)
	}
	if data, err := os.ReadFile(existing); err != nil || string(data) != "keep" {
		t.Fatalf("existing output modified: %q err=%v", data, err)
	}
	entries, _ := os.ReadDir(dir)
	for _, entry := range entries {
		if strings.HasPrefix(entry.Name(), ".fileforge-page-labels-") {
			t.Fatalf("staging file leaked: %s", entry.Name())
		}
	}

	if err := os.Remove(existing); err != nil {
		t.Fatalf("remove blocker: %v", err)
	}
	items, execErr = tool.ExecutePlan(context.Background(), request, plan, nil)
	if execErr != nil || len(items) != 1 || !items[0].Success {
		t.Fatalf("execute after removing blocker = items=%+v err=%v", items, execErr)
	}
	secondPlan, secondErr := tool.Plan(context.Background(), request)
	if secondErr != nil {
		t.Fatalf("second plan: %v", secondErr)
	}
	if secondPlan.Outputs[0].OutputPath != filepath.Join(dir, "doc_labels-2.pdf") {
		t.Fatalf("second planned output = %q", secondPlan.Outputs[0].OutputPath)
	}
}

func TestPageLabelsToolOutputWriteFailureAndCancellation(t *testing.T) {
	dir := t.TempDir()
	input := filepath.Join(dir, "doc.pdf")
	writeBlankPDFForTool(t, input, 2)
	outDir := filepath.Join(dir, "out")
	if err := os.Mkdir(outDir, 0o755); err != nil {
		t.Fatal(err)
	}

	tool := NewPageLabelsTool()
	request := pageLabelsTestRequest([]string{input}, "single", map[string]any{
		"mode":   "clear",
		"ranges": "[]",
	})
	request.OutputDir = outDir
	plan, planErr := tool.Plan(context.Background(), request)
	if planErr != nil {
		t.Fatalf("plan: %v", planErr)
	}
	if err := os.RemoveAll(outDir); err != nil {
		t.Fatal(err)
	}
	items, execErr := tool.ExecutePlan(context.Background(), request, plan, nil)
	if execErr == nil || execErr.DetailCode != engine.ErrorCodePageLabelsOutputWriteFailed {
		t.Fatalf("write failure = %+v, want %s", execErr, engine.ErrorCodePageLabelsOutputWriteFailed)
	}
	if len(items) != 1 || items[0].Success {
		t.Fatalf("items = %+v", items)
	}

	// Recreate the folder and cancel: no output must be left behind.
	if err := os.Mkdir(outDir, 0o755); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	items, execErr = tool.ExecutePlan(ctx, request, plan, nil)
	if execErr == nil || execErr.Code != "CANCELED" {
		t.Fatalf("cancel error = %+v, want CANCELED", execErr)
	}
	if len(items) != 1 || items[0].Success {
		t.Fatalf("cancel items = %+v", items)
	}
	if _, statErr := os.Stat(plan.Outputs[0].OutputPath); !errors.Is(statErr, os.ErrNotExist) {
		t.Fatalf("canceled execution created output (stat err = %v)", statErr)
	}
}

func TestPageLabelsToolExecuteSinglePlanError(t *testing.T) {
	dir := t.TempDir()
	input := filepath.Join(dir, "doc.pdf")
	writeBlankPDFForTool(t, input, 2)

	item, jobErr := NewPageLabelsTool().ExecuteSingle(context.Background(), pageLabelsTestRequest([]string{input}, "batch", map[string]any{"mode": "clear"}))
	if jobErr == nil || jobErr.DetailCode != engine.ErrorCodePageLabelsInvalidOptions {
		t.Fatalf("single error = %+v, want %s", jobErr, engine.ErrorCodePageLabelsInvalidOptions)
	}
	if item.Success {
		t.Fatalf("item = %+v, want failure", item)
	}
}
