package pdf

import (
	"context"
	"path/filepath"
	"testing"

	"fileforge-desktop/internal/models"
	"fileforge-desktop/internal/pdf/engine"
)

func flattenToolRequest(inputs []string, options map[string]any) models.JobRequest {
	return models.JobRequest{
		Mode:       "single",
		ToolID:     ToolIDPDFFlatten,
		InputPaths: inputs,
		Options:    options,
	}
}

func writeAnnotatedFixture(t *testing.T, path string) {
	t.Helper()

	base := filepath.Join(t.TempDir(), "base.pdf")
	writePDFFormFixture(t, base)
	addTextAnnotationForTool(t, base, path)
}

func TestFlattenToolLockPlanAndExecute(t *testing.T) {
	dir := t.TempDir()
	input := filepath.Join(dir, "sheet.pdf")
	writePDFFormFixture(t, input)

	tool := NewFlattenTool()
	request := flattenToolRequest([]string{input}, map[string]any{"mode": "lock"})
	plan, planErr := tool.Plan(context.Background(), request)
	if planErr != nil {
		t.Fatalf("plan: %v", planErr)
	}
	wantPath := filepath.Join(dir, "sheet_flattened.pdf")
	if plan.Outputs[0].OutputPath != wantPath {
		t.Fatalf("output = %q, want %q", plan.Outputs[0].OutputPath, wantPath)
	}
	if plan.EffectiveOptions["mode"] != "lock" {
		t.Fatalf("effective = %+v", plan.EffectiveOptions)
	}

	item, execErr := tool.ExecuteSingle(context.Background(), request)
	if execErr != nil {
		t.Fatalf("execute: %v", execErr)
	}
	if !item.Success || item.Details["method"] != engine.FlattenMethodLock {
		t.Fatalf("item = %+v", item)
	}
	fields, listErr := engine.ListFormFields(context.Background(), plan.Outputs[0].OutputPath)
	if listErr != nil {
		t.Fatalf("re-list: %v", listErr)
	}
	for _, field := range fields {
		if !field.ReadOnly {
			t.Fatalf("field %q is still editable", field.Name)
		}
	}
}

func TestFlattenToolAnnotationsPlanWithoutGhostscript(t *testing.T) {
	dir := t.TempDir()
	input := filepath.Join(dir, "sheet.pdf")
	writePDFFormFixture(t, input)

	original := engine.GhostscriptLookPath
	engine.GhostscriptLookPath = func() bool { return false }
	t.Cleanup(func() { engine.GhostscriptLookPath = original })

	tool := NewFlattenTool()
	plan, planErr := tool.Plan(context.Background(), flattenToolRequest([]string{input}, map[string]any{"mode": "annotations"}))
	if planErr != nil {
		t.Fatalf("plan error = %+v", planErr)
	}
	if len(plan.Outputs) != 1 {
		t.Fatalf("outputs = %+v", plan.Outputs)
	}
}

func TestFlattenToolBothFlattensAnnotationsAndFields(t *testing.T) {
	dir := t.TempDir()
	input := filepath.Join(dir, "annotated.pdf")
	writeAnnotatedFixture(t, input)

	tool := NewFlattenTool()
	request := flattenToolRequest([]string{input}, map[string]any{"mode": "both"})
	plan, planErr := tool.Plan(context.Background(), request)
	if planErr != nil {
		t.Fatalf("plan: %v", planErr)
	}
	item, execErr := tool.ExecuteSingle(context.Background(), request)
	if execErr != nil {
		t.Fatalf("execute: %v", execErr)
	}
	if !item.Success {
		t.Fatalf("item failed: %+v", item)
	}
	if item.Details["method"] != engine.FlattenMethodLockThenFlatten {
		t.Fatalf("method = %v", item.Details["method"])
	}
	if item.Details["annotationCount"] != 0 {
		t.Fatalf("annotations = %v", item.Details["annotationCount"])
	}
	if item.Details["fieldCount"] != 0 {
		t.Fatalf("fields = %v", item.Details["fieldCount"])
	}
	if _, statErr := engine.PageOpPageCount(plan.Outputs[0].OutputPath); statErr != nil {
		t.Fatalf("output unreadable: %v", statErr)
	}
}

func TestFlattenToolLockRejectsPDFWithoutFields(t *testing.T) {
	dir := t.TempDir()
	input := filepath.Join(dir, "plain.pdf")
	writeMultiPagePDFFixture(t, input, 1)

	tool := NewFlattenTool()
	_, planErr := tool.Plan(context.Background(), flattenToolRequest([]string{input}, map[string]any{"mode": "lock"}))
	if planErr == nil || planErr.DetailCode != engine.ErrorCodeFormsNoFields {
		t.Fatalf("plan error = %+v, want %s", planErr, engine.ErrorCodeFormsNoFields)
	}
}

func TestFlattenToolRejectsUnknownMode(t *testing.T) {
	dir := t.TempDir()
	input := filepath.Join(dir, "sheet.pdf")
	writePDFFormFixture(t, input)

	tool := NewFlattenTool()
	_, planErr := tool.Plan(context.Background(), flattenToolRequest([]string{input}, map[string]any{"mode": "raster"}))
	if planErr == nil || planErr.DetailCode != engine.ErrorCodeFlattenModeInvalid {
		t.Fatalf("plan error = %+v", planErr)
	}
}
