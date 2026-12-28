package pdf

import (
	"bytes"
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"fileforge-desktop/internal/models"
	"fileforge-desktop/internal/pdf/engine"
)

func repairRequest(inputs []string, mode string, options map[string]any) models.JobRequest {
	return models.JobRequest{
		ToolID:     ToolIDPDFRepair,
		Mode:       mode,
		InputPaths: inputs,
		Options:    options,
	}
}

func TestRepairToolManifest(t *testing.T) {
	manifest := NewRepairTool().Manifest()
	if manifest.ToolID != ToolIDPDFRepair || manifest.Domain != "pdf" {
		t.Fatalf("unexpected manifest: %+v", manifest)
	}
	if !manifest.SupportsSingle || !manifest.SupportsBatch {
		t.Fatal("expected repair to support single and batch")
	}
	if len(manifest.InputExtensions) != 1 || manifest.InputExtensions[0] != "pdf" {
		t.Fatalf("input extensions = %v", manifest.InputExtensions)
	}
	if len(manifest.OutputExtensions) != 1 || manifest.OutputExtensions[0] != "pdf" {
		t.Fatalf("output extensions = %v", manifest.OutputExtensions)
	}
}

func TestRepairToolPlanNamesOutputWithoutOpeningPDF(t *testing.T) {
	original := engine.GhostscriptLookPath
	engine.GhostscriptLookPath = func() bool { return false }
	t.Cleanup(func() { engine.GhostscriptLookPath = original })

	dir := t.TempDir()
	damaged := filepath.Join(dir, "broken.pdf")
	writeTruncatedRepairPDFForTool(t, damaged)

	plan, planErr := NewRepairTool().Plan(context.Background(), repairRequest([]string{damaged}, "single", nil))
	if planErr != nil {
		t.Fatalf("plan: %v", planErr)
	}
	want := filepath.Join(dir, "broken_repaired.pdf")
	if plan.Outputs[0].OutputPath != want {
		t.Fatalf("output = %q, want %q", plan.Outputs[0].OutputPath, want)
	}
	if _, statErr := os.Stat(want); !os.IsNotExist(statErr) {
		t.Fatal("planning must not create the output")
	}
	joined := strings.Join(plan.Warnings, "\n")
	if !strings.Contains(joined, "Ghostscript is not available") {
		t.Fatalf("warnings = %v, want the missing-fallback notice", plan.Warnings)
	}
}

func TestRepairToolPlanCollisionSafeNameAndOptionRejection(t *testing.T) {
	dir := t.TempDir()
	input := filepath.Join(dir, "broken.pdf")
	writeConformanceTestPDF(t, input)
	existing := filepath.Join(dir, "broken_repaired.pdf")
	if err := os.WriteFile(existing, []byte("taken"), 0o644); err != nil {
		t.Fatalf("write existing output: %v", err)
	}

	tool := NewRepairTool()
	plan, planErr := tool.Plan(context.Background(), repairRequest([]string{input}, "single", nil))
	if planErr != nil {
		t.Fatalf("plan: %v", planErr)
	}
	want := filepath.Join(dir, "broken_repaired-2.pdf")
	if plan.Outputs[0].OutputPath != want || !plan.Outputs[0].Adjusted {
		t.Fatalf("output = %+v, want adjusted %q", plan.Outputs[0], want)
	}
	_, unknownErr := tool.Plan(context.Background(), repairRequest([]string{input}, "single", map[string]any{"password": "x"}))
	if unknownErr == nil || unknownErr.DetailCode != engine.ErrorCodeValidation || !strings.Contains(unknownErr.Message, "password") {
		t.Fatalf("unknown option error = %+v", unknownErr)
	}
}

func TestRepairToolExecuteCleanCopy(t *testing.T) {
	dir := t.TempDir()
	input := filepath.Join(dir, "clean.pdf")
	writeConformanceTestPDF(t, input)
	before := fileSHA256(t, input)

	item, execErr := NewRepairTool().ExecuteSingle(context.Background(), repairRequest([]string{input}, "single", nil))
	if execErr != nil {
		t.Fatalf("execute: %v", execErr)
	}
	if !item.Success || item.OutputPath != filepath.Join(dir, "clean_repaired.pdf") {
		t.Fatalf("item = %+v", item)
	}
	if item.Details["strategy"] != engine.RepairStrategyCopy || item.Details["repaired"] != false || item.Details["pageCount"] != 1 {
		t.Fatalf("details = %+v", item.Details)
	}
	if !strings.Contains(item.Message, "already readable") {
		t.Fatalf("message = %q", item.Message)
	}
	if after := fileSHA256(t, input); after != before {
		t.Fatalf("input changed: %s -> %s", before, after)
	}
	inputBytes, _ := os.ReadFile(input)
	outputBytes, readErr := os.ReadFile(item.OutputPath)
	if readErr != nil || !bytes.Equal(inputBytes, outputBytes) {
		t.Fatalf("clean output mismatch: %v", readErr)
	}
}

func TestRepairToolExecuteDamagedNativeRecovery(t *testing.T) {
	dir := t.TempDir()
	input := filepath.Join(dir, "broken.pdf")
	output := filepath.Join(dir, "broken_repaired.pdf")
	writeTruncatedRepairPDFForTool(t, input)
	before := fileSHA256(t, input)

	item, execErr := NewRepairTool().ExecuteSingle(context.Background(), repairRequest([]string{input}, "single", nil))
	if execErr != nil {
		t.Fatalf("execute: %v", execErr)
	}
	if !item.Success || item.OutputPath != output {
		t.Fatalf("item = %+v", item)
	}
	if item.Details["strategy"] != engine.RepairStrategyNative || item.Details["repaired"] != true {
		t.Fatalf("details = %+v", item.Details)
	}
	if item.Details["pageCount"] != 1 || item.Details["pagesRecovered"] != 1 {
		t.Fatalf("page details = %+v", item.Details)
	}
	warnings, ok := item.Details["warnings"].([]string)
	if !ok || len(warnings) == 0 {
		t.Fatalf("warnings = %#v, want recovery warnings", item.Details["warnings"])
	}
	repairWarnings, ok := item.Details["repairWarnings"].([]map[string]any)
	if !ok || len(repairWarnings) == 0 {
		t.Fatalf("repairWarnings = %#v", item.Details["repairWarnings"])
	}
	if after := fileSHA256(t, input); after != before {
		t.Fatalf("input changed: %s -> %s", before, after)
	}
	if got := pageCountForTool(t, output); got != 1 {
		t.Fatalf("output pages = %d, want 1", got)
	}
	validatePDFForTool(t, output)
}

func TestRepairToolExecuteTypedFailures(t *testing.T) {
	dir := t.TempDir()
	empty := filepath.Join(dir, "empty.pdf")
	if err := os.WriteFile(empty, []byte("%PDF-1.7\n1 0 obj\n<< /Type /Catalog /Pages 2 0 R >>\nendobj\n2 0 obj\n<< /Type /Pages /Kids [] /Count 0 >>\nendobj\nstartxref\n999999\n%%EOF\n"), 0o644); err != nil {
		t.Fatalf("write empty PDF: %v", err)
	}
	plain := filepath.Join(dir, "plain.pdf")
	encrypted := filepath.Join(dir, "encrypted.pdf")
	writeConformanceTestPDF(t, plain)
	encryptPDFForTool(t, plain, encrypted, "secret", "owner")

	tests := []struct {
		name       string
		input      string
		wantCode   string
		wantOutput string
	}{
		{name: "zero pages", input: empty, wantCode: engine.ErrorCodeRepairNoPages, wantOutput: filepath.Join(dir, "empty_repaired.pdf")},
		{name: "encrypted", input: encrypted, wantCode: engine.ErrorCodeRepairEncrypted, wantOutput: filepath.Join(dir, "encrypted_repaired.pdf")},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			item, execErr := NewRepairTool().ExecuteSingle(context.Background(), repairRequest([]string{tc.input}, "single", nil))
			if execErr == nil || execErr.DetailCode != tc.wantCode {
				t.Fatalf("error = %+v, want %s", execErr, tc.wantCode)
			}
			if item.Success || item.Error == nil || item.Error.DetailCode != tc.wantCode {
				t.Fatalf("item = %+v", item)
			}
			if _, statErr := os.Stat(tc.wantOutput); !errors.Is(statErr, os.ErrNotExist) {
				t.Fatalf("failed repair must not create output, stat = %v", statErr)
			}
		})
	}
}

func TestRepairToolBatchPartialSuccess(t *testing.T) {
	dir := t.TempDir()
	good := filepath.Join(dir, "good.pdf")
	bad := filepath.Join(dir, "empty.pdf")
	writeTruncatedRepairPDFForTool(t, good)
	if err := os.WriteFile(bad, []byte("%PDF-1.7\n1 0 obj\n<< /Type /Catalog /Pages 2 0 R >>\nendobj\n2 0 obj\n<< /Type /Pages /Kids [] /Count 0 >>\nendobj\nstartxref\n999999\n%%EOF\n"), 0o644); err != nil {
		t.Fatalf("write empty PDF: %v", err)
	}

	items, batchErr := NewRepairTool().ExecuteBatch(context.Background(), repairRequest([]string{good, bad}, "batch", nil), nil)
	if batchErr == nil || batchErr.DetailCode != engine.ErrorCodeRepairFailed {
		t.Fatalf("batch error = %+v, want %s", batchErr, engine.ErrorCodeRepairFailed)
	}
	if len(items) != 2 || !items[0].Success || items[1].Success {
		t.Fatalf("items = %+v", items)
	}
	if items[1].Error == nil || items[1].Error.DetailCode != engine.ErrorCodeRepairNoPages {
		t.Fatalf("bad item error = %+v", items[1].Error)
	}
	if _, statErr := os.Stat(items[0].OutputPath); statErr != nil {
		t.Fatalf("good output missing: %v", statErr)
	}
	if _, statErr := os.Stat(items[1].OutputPath); !errors.Is(statErr, os.ErrNotExist) {
		t.Fatalf("bad output must not exist, stat = %v", statErr)
	}
}

func TestRepairToolMissingInputFailsPlan(t *testing.T) {
	dir := t.TempDir()
	_, planErr := NewRepairTool().Plan(context.Background(), repairRequest([]string{filepath.Join(dir, "missing.pdf")}, "single", nil))
	if planErr == nil || planErr.DetailCode != engine.ErrorCodeInvalidInputPDF {
		t.Fatalf("error = %+v, want %s", planErr, engine.ErrorCodeInvalidInputPDF)
	}
}
