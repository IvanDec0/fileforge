package pdf

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"fileforge-desktop/internal/models"
	"fileforge-desktop/internal/pdf/engine"
)

func writePDFFormFixture(t *testing.T, path string) {
	t.Helper()
	writeFormPDFForTool(t, path, 0)
}

func formsToolRequest(mode string, inputs []string, options map[string]any) models.JobRequest {
	return models.JobRequest{
		Mode:       mode,
		ToolID:     ToolIDPDFForms,
		InputPaths: inputs,
		Options:    options,
	}
}

func TestFormsPlanListResolvesJSONSidecar(t *testing.T) {
	dir := t.TempDir()
	input := filepath.Join(dir, "sheet.pdf")
	writePDFFormFixture(t, input)

	tool := NewFormsTool()
	plan, planErr := tool.Plan(context.Background(), formsToolRequest("single", []string{input}, map[string]any{"mode": "list"}))
	if planErr != nil {
		t.Fatalf("plan: %v", planErr)
	}
	wantPath := filepath.Join(dir, "sheet_form.json")
	if len(plan.Outputs) != 1 || plan.Outputs[0].OutputPath != wantPath {
		t.Fatalf("outputs = %+v, want %s", plan.Outputs, wantPath)
	}
	if plan.EffectiveOptions["mode"] != "list" {
		t.Fatalf("effective options = %+v", plan.EffectiveOptions)
	}
}

func TestFormsExecuteListWritesSidecarAndDetails(t *testing.T) {
	dir := t.TempDir()
	input := filepath.Join(dir, "sheet.pdf")
	writePDFFormFixture(t, input)

	tool := NewFormsTool()
	request := formsToolRequest("single", []string{input}, map[string]any{"mode": "list"})
	item, execErr := tool.ExecuteSingle(context.Background(), request)
	if execErr != nil {
		t.Fatalf("execute: %v", execErr)
	}
	if !item.Success {
		t.Fatalf("item failed: %+v", item)
	}
	sidecar := filepath.Join(dir, "sheet_form.json")
	if _, statErr := os.Stat(sidecar); statErr != nil {
		t.Fatalf("sidecar missing: %v", statErr)
	}
	fields, ok := item.Details["fields"].([]engine.FormField)
	if !ok || len(fields) != 4 {
		t.Fatalf("details fields = %#v", item.Details["fields"])
	}
	if item.Details["fieldCount"] != 4 {
		t.Fatalf("field count = %v", item.Details["fieldCount"])
	}
	if item.OutputPath != sidecar {
		t.Fatalf("output path = %q", item.OutputPath)
	}
}

func TestFormsFillWritesTypedValues(t *testing.T) {
	dir := t.TempDir()
	input := filepath.Join(dir, "sheet.pdf")
	writePDFFormFixture(t, input)

	tool := NewFormsTool()
	request := formsToolRequest("single", []string{input}, map[string]any{
		"mode": "fill",
		"values": map[string]any{
			"name":  "Bob",
			"agree": false,
			"color": "blue",
			"city":  "Rome",
		},
	})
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

	fields, listErr := engine.ListFormFields(context.Background(), plan.Outputs[0].OutputPath)
	if listErr != nil {
		t.Fatalf("re-list: %v", listErr)
	}
	byName := engine.FormFieldByName(fields)
	if byName["name"].Value != "Bob" || byName["agree"].Value != false || byName["color"].Value != "blue" || byName["city"].Value != "Rome" {
		t.Fatalf("fields = %+v", byName)
	}
	if item.Details["locked"] != false {
		t.Fatalf("locked = %v", item.Details["locked"])
	}
}

func TestFormsPlanRejectsUnknownFieldAndTypeMismatch(t *testing.T) {
	dir := t.TempDir()
	input := filepath.Join(dir, "sheet.pdf")
	writePDFFormFixture(t, input)

	tool := NewFormsTool()
	cases := []struct {
		name   string
		values map[string]any
		code   string
	}{
		{name: "unknown", values: map[string]any{"missing": "x"}, code: engine.ErrorCodeFormsUnknownField},
		{name: "type", values: map[string]any{"agree": []string{"x"}}, code: engine.ErrorCodeFormsTypeMismatch},
	}
	for _, testCase := range cases {
		t.Run(testCase.name, func(t *testing.T) {
			_, planErr := tool.Plan(context.Background(), formsToolRequest("single", []string{input}, map[string]any{
				"mode":   "fill",
				"values": testCase.values,
			}))
			if planErr == nil || planErr.DetailCode != testCase.code {
				t.Fatalf("plan error = %+v, want %s", planErr, testCase.code)
			}
		})
	}
}

func TestFormsJSONRoundTripThroughFormData(t *testing.T) {
	dir := t.TempDir()
	input := filepath.Join(dir, "sheet.pdf")
	sidecar := filepath.Join(dir, "sheet_form.json")
	writePDFFormFixture(t, input)

	tool := NewFormsTool()
	listRequest := formsToolRequest("single", []string{input}, map[string]any{"mode": "list"})
	if _, listErr := tool.Plan(context.Background(), listRequest); listErr != nil {
		t.Fatalf("list plan: %v", listErr)
	}
	if _, execErr := tool.ExecuteSingle(context.Background(), listRequest); execErr != nil {
		t.Fatalf("list execute: %v", execErr)
	}

	raw, err := os.ReadFile(sidecar)
	if err != nil {
		t.Fatalf("read sidecar: %v", err)
	}

	fillRequest := formsToolRequest("single", []string{input}, map[string]any{
		"mode":     "fill",
		"formData": string(raw),
	})
	if _, planErr := tool.Plan(context.Background(), fillRequest); planErr != nil {
		t.Fatalf("fill plan from formData: %v", planErr)
	}
	item, execErr := tool.ExecuteSingle(context.Background(), fillRequest)
	if execErr != nil {
		t.Fatalf("fill execute: %v", execErr)
	}
	if !item.Success {
		t.Fatalf("item failed: %+v", item)
	}
}

func TestFormsCSVBatchFillsThreeInputs(t *testing.T) {
	dir := t.TempDir()
	inputs := []string{
		filepath.Join(dir, "one.pdf"),
		filepath.Join(dir, "two.pdf"),
		filepath.Join(dir, "three.pdf"),
	}
	for _, input := range inputs {
		writePDFFormFixture(t, input)
	}

	csvPath := filepath.Join(dir, "values.csv")
	csv := "name,agree,city\nAlice,true,Paris\nBob,false,Rome\nCarol,true,Paris\n"
	if err := os.WriteFile(csvPath, []byte(csv), 0o644); err != nil {
		t.Fatalf("write csv: %v", err)
	}

	tool := NewFormsTool()
	request := formsToolRequest("batch", inputs, map[string]any{
		"mode":    "fill",
		"csvPath": csvPath,
	})
	plan, planErr := tool.Plan(context.Background(), request)
	if planErr != nil {
		t.Fatalf("plan: %v", planErr)
	}
	items, execErr := tool.ExecuteBatch(context.Background(), request, nil)
	if execErr != nil {
		t.Fatalf("execute: %v", execErr)
	}
	if len(items) != 3 {
		t.Fatalf("items = %d", len(items))
	}
	wantNames := []string{"Alice", "Bob", "Carol"}
	for index, item := range items {
		if !item.Success {
			t.Fatalf("item %d failed: %+v", index, item)
		}
		fields, listErr := engine.ListFormFields(context.Background(), plan.Outputs[index].OutputPath)
		if listErr != nil {
			t.Fatalf("re-list %d: %v", index, listErr)
		}
		if got := engine.FormFieldByName(fields)["name"].Value; got != wantNames[index] {
			t.Fatalf("input %d name = %v, want %s", index, got, wantNames[index])
		}
	}
}

func TestFormsCSVFileColumnMatchesInputs(t *testing.T) {
	dir := t.TempDir()
	inputs := []string{
		filepath.Join(dir, "one.pdf"),
		filepath.Join(dir, "two.pdf"),
	}
	for _, input := range inputs {
		writePDFFormFixture(t, input)
	}

	csv := "file,name\ntwo.pdf,Bob\none.pdf,Alice\n"
	tool := NewFormsTool()
	request := formsToolRequest("batch", inputs, map[string]any{
		"mode":    "fill",
		"csvData": csv,
	})
	plan, planErr := tool.Plan(context.Background(), request)
	if planErr != nil {
		t.Fatalf("plan: %v", planErr)
	}
	if _, execErr := tool.ExecuteBatch(context.Background(), request, nil); execErr != nil {
		t.Fatalf("execute: %v", execErr)
	}
	first, listErr := engine.ListFormFields(context.Background(), plan.Outputs[0].OutputPath)
	if listErr != nil {
		t.Fatalf("re-list: %v", listErr)
	}
	if got := engine.FormFieldByName(first)["name"].Value; got != "Alice" {
		t.Fatalf("one.pdf name = %v, want Alice", got)
	}
}

func TestFormsLockMakesFieldsReadOnly(t *testing.T) {
	dir := t.TempDir()
	input := filepath.Join(dir, "sheet.pdf")
	writePDFFormFixture(t, input)

	tool := NewFormsTool()
	request := formsToolRequest("single", []string{input}, map[string]any{"mode": "lock"})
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

func TestFormsBatchKeepsPartialSuccess(t *testing.T) {
	dir := t.TempDir()
	good := filepath.Join(dir, "good.pdf")
	bad := filepath.Join(dir, "bad.pdf")
	writePDFFormFixture(t, good)
	if err := os.WriteFile(bad, []byte("not a pdf"), 0o644); err != nil {
		t.Fatalf("write bad: %v", err)
	}

	tool := NewFormsTool()
	request := formsToolRequest("batch", []string{good, bad}, map[string]any{"mode": "list"})
	if _, planErr := tool.Plan(context.Background(), request); planErr != nil {
		t.Fatalf("plan should stay alive for an unreadable input: %v", planErr)
	}
	items, execErr := tool.ExecuteBatch(context.Background(), request, nil)
	if execErr == nil {
		t.Fatal("expected the batch aggregate error")
	}
	if len(items) != 2 || !items[0].Success || items[1].Success {
		t.Fatalf("items = %+v", items)
	}
}

func TestFormsPlanRejectsPageAndFieldLimits(t *testing.T) {
	t.Run("pages", func(t *testing.T) {
		dir := t.TempDir()
		input := filepath.Join(dir, "large.pdf")
		writeMultiPagePDFFixture(t, input, engine.FormMaxPageCount+1)

		tool := NewFormsTool()
		_, planErr := tool.Plan(context.Background(), formsToolRequest("single", []string{input}, map[string]any{"mode": "list"}))
		if planErr == nil || planErr.DetailCode != engine.ErrorCodeFormsPageLimit {
			t.Fatalf("plan error = %+v, want %s", planErr, engine.ErrorCodeFormsPageLimit)
		}
	})

	t.Run("fields", func(t *testing.T) {
		dir := t.TempDir()
		input := filepath.Join(dir, "many.pdf")

		writeFormPDFForTool(t, input, engine.FormMaxFieldCount+1)

		tool := NewFormsTool()
		_, planErr := tool.Plan(context.Background(), formsToolRequest("single", []string{input}, map[string]any{"mode": "list"}))
		if planErr == nil || planErr.DetailCode != engine.ErrorCodeFormsFieldLimit {
			t.Fatalf("plan error = %+v, want %s", planErr, engine.ErrorCodeFormsFieldLimit)
		}
	})
}

func TestFormsEffectiveOptionsNeverEchoValues(t *testing.T) {
	dir := t.TempDir()
	input := filepath.Join(dir, "sheet.pdf")
	writePDFFormFixture(t, input)

	tool := NewFormsTool()
	plan, planErr := tool.Plan(context.Background(), formsToolRequest("single", []string{input}, map[string]any{
		"mode":   "fill",
		"values": map[string]any{"name": "Sensitive Name"},
	}))
	if planErr != nil {
		t.Fatalf("plan: %v", planErr)
	}
	payload, err := json.Marshal(plan.EffectiveOptions)
	if err != nil {
		t.Fatalf("marshal: %v", err)
	}
	if strings.Contains(string(payload), "Sensitive Name") {
		t.Fatalf("effective options echoed a field value: %s", payload)
	}
}
