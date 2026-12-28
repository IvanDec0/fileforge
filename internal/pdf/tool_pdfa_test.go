package pdf

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"fileforge-desktop/internal/models"
	"fileforge-desktop/internal/pdf/engine"
)

func pdfaRequest(inputs []string, mode string, options map[string]any) models.JobRequest {
	return models.JobRequest{
		ToolID:     ToolIDPDFPDFA,
		Mode:       mode,
		InputPaths: inputs,
		Options:    options,
	}
}

func stubPDFAGhostscript(t *testing.T, available bool, runner func(ctx context.Context, inputPath, outputPath, profile string) *engine.PageOpError) {
	t.Helper()
	originalRunner := engine.PDFAGhostscriptRunner
	originalLookPath := engine.GhostscriptLookPath
	t.Cleanup(func() {
		engine.PDFAGhostscriptRunner = originalRunner
		engine.GhostscriptLookPath = originalLookPath
	})
	engine.GhostscriptLookPath = func() bool { return available }
	if runner != nil {
		engine.PDFAGhostscriptRunner = runner
	}
}

func TestPDFAToolManifest(t *testing.T) {
	manifest := NewPDFATool().Manifest()
	if manifest.ToolID != ToolIDPDFPDFA || manifest.Domain != "pdf" {
		t.Fatalf("unexpected manifest: %+v", manifest)
	}
	if !manifest.SupportsSingle || !manifest.SupportsBatch {
		t.Fatal("expected PDF/A to support single and batch")
	}
	if len(manifest.InputExtensions) != 1 || manifest.InputExtensions[0] != "pdf" {
		t.Fatalf("input extensions = %v", manifest.InputExtensions)
	}
	if len(manifest.OutputExtensions) != 1 || manifest.OutputExtensions[0] != "pdf" {
		t.Fatalf("output extensions = %v", manifest.OutputExtensions)
	}
}

func TestPDFAToolPlanWritesNothingAndKeepsEffectiveProfile(t *testing.T) {
	stubPDFAGhostscript(t, true, nil)
	if runtime.GOOS != "windows" {
		t.Setenv("PATH", t.TempDir())
	}

	dir := t.TempDir()
	input := filepath.Join(dir, "doc.pdf")
	writeConformanceTestPDF(t, input)

	tool := NewPDFATool()
	plan, planErr := tool.Plan(context.Background(), pdfaRequest([]string{input}, "single", map[string]any{
		"profile": "pdfa-3b",
	}))
	if planErr != nil {
		t.Fatalf("plan: %v", planErr)
	}
	if !plan.Success || len(plan.Outputs) != 1 {
		t.Fatalf("unexpected plan: %+v", plan)
	}
	want := filepath.Join(dir, "doc_pdfa.pdf")
	if plan.Outputs[0].OutputPath != want {
		t.Fatalf("output = %q, want %q", plan.Outputs[0].OutputPath, want)
	}
	if plan.EffectiveOptions["profile"] != "pdfa-3b" {
		t.Fatalf("effective options = %+v", plan.EffectiveOptions)
	}
	if _, statErr := os.Stat(plan.Outputs[0].OutputPath); !os.IsNotExist(statErr) {
		t.Fatal("planning must not create the output")
	}
	joined := strings.Join(plan.Warnings, "\n")
	if !strings.Contains(joined, "Ghostscript") {
		t.Fatalf("plan warnings = %v, want the rewrite tradeoff", plan.Warnings)
	}
	if !strings.Contains(joined, "veraPDF is not installed") {
		t.Fatalf("plan warnings = %v, want the no-veraPDF notice", plan.Warnings)
	}
}

func TestPDFAToolPlanDefaultsAndCollisionSafeName(t *testing.T) {
	stubPDFAGhostscript(t, true, nil)
	dir := t.TempDir()
	input := filepath.Join(dir, "doc.pdf")
	writeConformanceTestPDF(t, input)
	existing := filepath.Join(dir, "doc_pdfa.pdf")
	if err := os.WriteFile(existing, []byte("taken"), 0o644); err != nil {
		t.Fatalf("create colliding output: %v", err)
	}

	plan, planErr := NewPDFATool().Plan(context.Background(), pdfaRequest([]string{input}, "single", nil))
	if planErr != nil {
		t.Fatalf("plan: %v", planErr)
	}
	want := filepath.Join(dir, "doc_pdfa-2.pdf")
	if plan.Outputs[0].OutputPath != want {
		t.Fatalf("output = %q, want %q", plan.Outputs[0].OutputPath, want)
	}
	if !plan.Outputs[0].Adjusted || len(plan.Outputs[0].Warnings) == 0 {
		t.Fatalf("expected adjusted output warning, got %+v", plan.Outputs[0])
	}
	if plan.EffectiveOptions["profile"] != engine.PDFAProfile2B {
		t.Fatalf("default effective profile = %v, want %s", plan.EffectiveOptions["profile"], engine.PDFAProfile2B)
	}
}

func TestPDFAToolPlanRejectsInvalidProfileAndUnknownOption(t *testing.T) {
	stubPDFAGhostscript(t, true, nil)
	dir := t.TempDir()
	input := filepath.Join(dir, "doc.pdf")
	writeConformanceTestPDF(t, input)

	tool := NewPDFATool()
	_, invalidProfile := tool.Plan(context.Background(), pdfaRequest([]string{input}, "single", map[string]any{"profile": "pdfa-9"}))
	if invalidProfile == nil || invalidProfile.DetailCode != engine.ErrorCodePDFAProfileInvalid {
		t.Fatalf("invalid profile error = %+v, want %s", invalidProfile, engine.ErrorCodePDFAProfileInvalid)
	}
	_, nonString := tool.Plan(context.Background(), pdfaRequest([]string{input}, "single", map[string]any{"profile": 2}))
	if nonString == nil || nonString.DetailCode != engine.ErrorCodePDFAProfileInvalid {
		t.Fatalf("non-string profile error = %+v, want %s", nonString, engine.ErrorCodePDFAProfileInvalid)
	}
	_, unknown := tool.Plan(context.Background(), pdfaRequest([]string{input}, "single", map[string]any{"compress": true}))
	if unknown == nil || unknown.DetailCode != engine.ErrorCodeValidation || !strings.Contains(unknown.Message, "compress") {
		t.Fatalf("unknown option error = %+v", unknown)
	}
}

func TestPDFAToolPlanRequiresGhostscript(t *testing.T) {
	stubPDFAGhostscript(t, false, nil)
	dir := t.TempDir()
	input := filepath.Join(dir, "doc.pdf")
	writeConformanceTestPDF(t, input)

	_, planErr := NewPDFATool().Plan(context.Background(), pdfaRequest([]string{input}, "single", nil))
	if planErr == nil || planErr.DetailCode != engine.ErrorCodePDFAGhostscriptMissing {
		t.Fatalf("error = %+v, want %s", planErr, engine.ErrorCodePDFAGhostscriptMissing)
	}
	if !strings.Contains(planErr.Message, "Ghostscript") {
		t.Fatalf("message = %q, want install guidance", planErr.Message)
	}
	if _, statErr := os.Stat(filepath.Join(dir, "doc_pdfa.pdf")); !os.IsNotExist(statErr) {
		t.Fatalf("missing gs must not create an output, stat = %v", statErr)
	}
}

func TestPDFAToolExecuteSingleFakeRunnerValidatesAndPublishes(t *testing.T) {
	if runtime.GOOS != "windows" {
		t.Setenv("PATH", t.TempDir())
	}
	dir := t.TempDir()
	input := filepath.Join(dir, "doc.pdf")
	output := filepath.Join(dir, "doc_pdfa.pdf")
	writeConformanceTestPDF(t, input)
	before := fileSHA256(t, input)

	stubPDFAGhostscript(t, true, func(_ context.Context, _, outputPath, profile string) *engine.PageOpError {
		if profile != engine.PDFAProfile2B {
			t.Fatalf("profile = %q, want %s", profile, engine.PDFAProfile2B)
		}
		writeMinimalPDFAFixture(t, outputPath, profile)
		return nil
	})

	item, execErr := NewPDFATool().ExecuteSingle(context.Background(), pdfaRequest([]string{input}, "single", map[string]any{
		"profile": "pdfa-2b",
	}))
	if execErr != nil {
		t.Fatalf("execute: %v", execErr)
	}
	if !item.Success || item.OutputPath != output {
		t.Fatalf("item = %+v", item)
	}
	if item.Details["profile"] != engine.PDFAProfile2B || item.Details["authoritative"] != false || item.Details["ready"] != true {
		t.Fatalf("details = %+v", item.Details)
	}
	summary, ok := item.Details["summary"].(map[string]any)
	if !ok || summary["fail"] != 0 {
		t.Fatalf("details summary = %#v", item.Details["summary"])
	}
	if _, ok := item.Details["checks"].([]engine.ConformanceCheck); !ok {
		t.Fatalf("details checks = %#v", item.Details["checks"])
	}
	warnings, ok := item.Details["warnings"].([]string)
	if !ok || len(warnings) == 0 {
		t.Fatalf("details warnings = %#v, want the no-veraPDF notice", item.Details["warnings"])
	}
	if after := fileSHA256(t, input); after != before {
		t.Fatalf("input changed: %s -> %s", before, after)
	}
	report, readinessErr := engine.AnalyzeConformance(context.Background(), output, engine.PDFAProfile2B, engine.ConformanceModeReadiness)
	if readinessErr != nil {
		t.Fatalf("validate output: %v", readinessErr)
	}
	if report.Summary.Fail != 0 {
		t.Fatalf("output failed readiness: %+v", report.Checks)
	}
}

func TestPDFAToolExecutePlanUsesPlannedProfile(t *testing.T) {
	if runtime.GOOS != "windows" {
		t.Setenv("PATH", t.TempDir())
	}
	dir := t.TempDir()
	input := filepath.Join(dir, "doc.pdf")
	writeConformanceTestPDF(t, input)

	var seenProfile string
	stubPDFAGhostscript(t, true, func(_ context.Context, _, outputPath, profile string) *engine.PageOpError {
		seenProfile = profile
		writeMinimalPDFAFixture(t, outputPath, profile)
		return nil
	})

	tool := NewPDFATool()
	req := pdfaRequest([]string{input}, "single", map[string]any{"profile": "pdfa-2b"})
	plan, planErr := tool.Plan(context.Background(), req)
	if planErr != nil {
		t.Fatalf("plan: %v", planErr)
	}
	plan.EffectiveOptions["profile"] = engine.PDFAProfile3B
	items, execErr := tool.ExecutePlan(context.Background(), req, plan, nil)
	if execErr != nil {
		t.Fatalf("execute plan: %v", execErr)
	}
	if seenProfile != engine.PDFAProfile3B {
		t.Fatalf("profile = %q, want the planned %s", seenProfile, engine.PDFAProfile3B)
	}
	if !items[0].Success || items[0].Details["profile"] != engine.PDFAProfile3B {
		t.Fatalf("item = %+v", items[0])
	}
}

func TestPDFAToolExecuteSingleFailsNonConformantOutput(t *testing.T) {
	if runtime.GOOS != "windows" {
		t.Setenv("PATH", t.TempDir())
	}
	dir := t.TempDir()
	input := filepath.Join(dir, "plain.pdf")
	writeConformanceTestPDF(t, input)
	content, err := os.ReadFile(input)
	if err != nil {
		t.Fatalf("read input: %v", err)
	}
	stubPDFAGhostscript(t, true, func(_ context.Context, _, outputPath, _ string) *engine.PageOpError {
		if writeErr := os.WriteFile(outputPath, content, 0o644); writeErr != nil {
			return &engine.PageOpError{Code: engine.ErrorCodePDFAFailed, Message: "write failed", Cause: writeErr}
		}
		return nil
	})

	item, execErr := NewPDFATool().ExecuteSingle(context.Background(), pdfaRequest([]string{input}, "single", nil))
	if execErr == nil || execErr.DetailCode != engine.ErrorCodePDFAVerifyFailed {
		t.Fatalf("error = %+v, want %s", execErr, engine.ErrorCodePDFAVerifyFailed)
	}
	if item.Success {
		t.Fatalf("expected failed item, got %+v", item)
	}
	if _, statErr := os.Stat(item.OutputPath); !errors.Is(statErr, os.ErrNotExist) {
		t.Fatalf("non-conformant output must not be published, stat = %v", statErr)
	}
}

func TestPDFAToolBatchKeepsGoodAndFailsBad(t *testing.T) {
	if runtime.GOOS != "windows" {
		t.Setenv("PATH", t.TempDir())
	}
	dir := t.TempDir()
	good := filepath.Join(dir, "good.pdf")
	bad := filepath.Join(dir, "bad.pdf")
	writeConformanceTestPDF(t, good)
	writeConformanceTestPDF(t, bad)

	stubPDFAGhostscript(t, true, func(_ context.Context, inputPath, outputPath, profile string) *engine.PageOpError {
		if filepath.Base(inputPath) == "bad.pdf" {
			return &engine.PageOpError{Code: engine.ErrorCodePDFAFailed, Message: "Ghostscript failed on bad.pdf"}
		}
		writeMinimalPDFAFixture(t, outputPath, profile)
		return nil
	})

	items, batchErr := NewPDFATool().ExecuteBatch(context.Background(), pdfaRequest([]string{good, bad}, "batch", nil), nil)
	if batchErr == nil || batchErr.DetailCode != engine.ErrorCodePDFAFailed {
		t.Fatalf("batch error = %+v, want %s", batchErr, engine.ErrorCodePDFAFailed)
	}
	if len(items) != 2 || !items[0].Success || items[1].Success {
		t.Fatalf("items = %+v", items)
	}
	if items[1].Error == nil || items[1].Error.DetailCode != engine.ErrorCodePDFAFailed {
		t.Fatalf("bad item error = %+v", items[1].Error)
	}
	if _, statErr := os.Stat(items[0].OutputPath); statErr != nil {
		t.Fatalf("good output missing: %v", statErr)
	}
	if _, statErr := os.Stat(items[1].OutputPath); !errors.Is(statErr, os.ErrNotExist) {
		t.Fatalf("bad output must not exist, stat = %v", statErr)
	}
	fileErrors, ok := batchErr.Details["fileErrors"].([]map[string]any)
	if !ok || len(fileErrors) != 1 {
		t.Fatalf("fileErrors = %#v", batchErr.Details["fileErrors"])
	}
}

func TestPDFAToolRealGhostscriptIntegration(t *testing.T) {
	if testing.Short() {
		t.Skip("real Ghostscript integration skipped in -short")
	}
	if _, err := exec.LookPath("gs"); err != nil {
		t.Skip("Ghostscript (gs) is not installed")
	}

	dir := t.TempDir()
	input := filepath.Join(dir, "doc.pdf")
	writeConformanceTestPDF(t, input)
	before := fileSHA256(t, input)

	item, execErr := NewPDFATool().ExecuteSingle(context.Background(), pdfaRequest([]string{input}, "single", map[string]any{
		"profile": "pdfa-2b",
	}))
	if execErr != nil {
		t.Fatalf("execute: %v", execErr)
	}
	if !item.Success || item.Details["profile"] != engine.PDFAProfile2B {
		t.Fatalf("item = %+v", item)
	}
	if after := fileSHA256(t, input); after != before {
		t.Fatalf("input changed: %s -> %s", before, after)
	}
	report, readinessErr := engine.AnalyzeConformance(context.Background(), item.OutputPath, engine.PDFAProfile2B, engine.ConformanceModeReadiness)
	if readinessErr != nil {
		t.Fatalf("validate output: %v", readinessErr)
	}
	if report.Summary.Fail != 0 {
		t.Fatalf("output failed readiness: %+v", report.Checks)
	}
}
