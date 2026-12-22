package engine

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"fileforge-desktop/internal/testutil"

	"github.com/IvanDec0/go-pdfgen/pdfgen"
)

// writeFormFixturePDF creates a one-page AcroForm with one field of each type
// the forms tool supports: text, checkbox, radio, combo and list.
func writeFormFixturePDF(t *testing.T, path string) {
	t.Helper()
	writeFormFixturePDFWithFlags(t, path, false, false)
}

func writeFormFixturePDFWithFlags(t *testing.T, path string, nameRequired, nameReadOnly bool) {
	t.Helper()

	doc, err := pdfgen.New(pdfgen.WithUnit(pdfgen.UnitPoint))
	if err != nil {
		t.Fatalf("new form fixture: %v", err)
	}
	if err := doc.SetFont("Helvetica", "", 12); err != nil {
		t.Fatalf("set fixture font: %v", err)
	}
	if err := doc.AddPage(); err != nil {
		t.Fatalf("add fixture page: %v", err)
	}
	doc.Text(40, 40, "FORM FIXTURE")
	if err := doc.AddFormField(pdfgen.FormField{
		Name: "name", Type: pdfgen.FormFieldText, X: 40, Y: 700, Width: 200, Height: 20,
		Value: "Alice", Required: nameRequired, ReadOnly: nameReadOnly,
	}); err != nil {
		t.Fatalf("text field: %v", err)
	}
	if err := doc.AddFormField(pdfgen.FormField{
		Name: "agree", Type: pdfgen.FormFieldCheckbox, X: 40, Y: 660, Width: 14, Height: 14, Checked: true,
	}); err != nil {
		t.Fatalf("checkbox field: %v", err)
	}
	if err := doc.AddFormField(pdfgen.FormField{
		Name: "color", Type: pdfgen.FormFieldRadio, Option: "red", Checked: true,
		X: 40, Y: 620, Width: 14, Height: 14,
	}); err != nil {
		t.Fatalf("radio red field: %v", err)
	}
	if err := doc.AddFormField(pdfgen.FormField{
		Name: "color", Type: pdfgen.FormFieldRadio, Option: "blue",
		X: 60, Y: 620, Width: 14, Height: 14,
	}); err != nil {
		t.Fatalf("radio blue field: %v", err)
	}
	if err := doc.AddFormField(pdfgen.FormField{
		Name: "city", Type: pdfgen.FormFieldDropdown, X: 40, Y: 570, Width: 150, Height: 20,
		Options: []string{"Paris", "Rome"}, Value: "Paris",
	}); err != nil {
		t.Fatalf("combo field: %v", err)
	}
	if err := doc.AddFormField(pdfgen.FormField{
		Name: "tags", Type: pdfgen.FormFieldListBox, X: 40, Y: 480, Width: 120, Height: 50,
		Options: []string{"alpha", "beta", "gamma"}, Multi: true,
	}); err != nil {
		t.Fatalf("list field: %v", err)
	}
	if err := doc.SaveFile(path); err != nil {
		t.Fatalf("save form fixture: %v", err)
	}
}

func TestListFormFieldsReportsEveryType(t *testing.T) {
	dir := t.TempDir()
	input := filepath.Join(dir, "form.pdf")
	writeFormFixturePDF(t, input)

	fields, listErr := ListFormFields(context.Background(), input)
	if listErr != nil {
		t.Fatalf("list: %v", listErr)
	}
	if len(fields) != 5 {
		t.Fatalf("fields = %d, want 5: %+v", len(fields), fields)
	}

	byName := FormFieldByName(fields)
	if byName["name"].Type != FormFieldTypeText || byName["name"].Value != "Alice" {
		t.Fatalf("text field = %+v", byName["name"])
	}
	if byName["agree"].Type != FormFieldTypeCheckbox || byName["agree"].Value != true {
		t.Fatalf("checkbox field = %+v", byName["agree"])
	}
	if byName["color"].Type != FormFieldTypeRadio || byName["color"].Value != "red" {
		t.Fatalf("radio field = %+v", byName["color"])
	}
	if got, want := byName["color"].Options, []string{"red", "blue"}; strings.Join(got, ",") != strings.Join(want, ",") {
		t.Fatalf("radio options = %v, want %v", got, want)
	}
	if byName["city"].Type != FormFieldTypeCombo || byName["city"].Value != "Paris" {
		t.Fatalf("combo field = %+v", byName["city"])
	}
	if byName["tags"].Type != FormFieldTypeList {
		t.Fatalf("list field = %+v", byName["tags"])
	}
	if byName["name"].Required || byName["name"].ReadOnly {
		t.Fatalf("plain field flags = %+v", byName["name"])
	}
}

func TestListFormFieldsReadsRequiredAndReadOnlyFlags(t *testing.T) {
	dir := t.TempDir()
	input := filepath.Join(dir, "form.pdf")
	writeFormFixturePDFWithFlags(t, input, true, true)

	fields, listErr := ListFormFields(context.Background(), input)
	if listErr != nil {
		t.Fatalf("list: %v", listErr)
	}
	field := FormFieldByName(fields)["name"]
	if !field.Required || !field.ReadOnly {
		t.Fatalf("flags = %+v, want required and read-only", field)
	}
}

func TestFillFormFieldsWritesEverySupportedType(t *testing.T) {
	dir := t.TempDir()
	input := filepath.Join(dir, "form.pdf")
	output := filepath.Join(dir, "form_filled.pdf")
	writeFormFixturePDF(t, input)

	outcome, fillErr := FillFormFields(context.Background(), input, output, map[string]any{
		"name":  "Bob",
		"agree": false,
		"color": "blue",
		"city":  "Rome",
		"tags":  []any{"beta", "gamma"},
	}, false)
	if fillErr != nil {
		t.Fatalf("fill: %v", fillErr)
	}
	if len(outcome.FilledFields) != 5 {
		t.Fatalf("filled = %v", outcome.FilledFields)
	}

	fields, listErr := ListFormFields(context.Background(), output)
	if listErr != nil {
		t.Fatalf("re-list: %v", listErr)
	}
	byName := FormFieldByName(fields)
	if byName["name"].Value != "Bob" {
		t.Fatalf("name = %v", byName["name"].Value)
	}
	if byName["agree"].Value != false {
		t.Fatalf("agree = %v", byName["agree"].Value)
	}
	if byName["color"].Value != "blue" {
		t.Fatalf("color = %v", byName["color"].Value)
	}
	if byName["city"].Value != "Rome" {
		t.Fatalf("city = %v", byName["city"].Value)
	}
	if got := byName["tags"].Value; fmt.Sprint(got) != "[beta gamma]" {
		t.Fatalf("tags = %v", got)
	}
}

func TestFillFormFieldsRejectsUnknownFieldAndTypeMismatch(t *testing.T) {
	dir := t.TempDir()
	input := filepath.Join(dir, "form.pdf")
	writeFormFixturePDF(t, input)

	cases := []struct {
		name   string
		values map[string]any
		code   string
		field  string
	}{
		{name: "unknown", values: map[string]any{"nope": "x"}, code: ErrorCodeFormsUnknownField, field: "nope"},
		{name: "checkbox text", values: map[string]any{"agree": "maybe"}, code: ErrorCodeFormsTypeMismatch, field: "agree"},
		{name: "radio value", values: map[string]any{"color": "green"}, code: ErrorCodeFormsValueInvalid, field: "color"},
		{name: "combo type", values: map[string]any{"city": true}, code: ErrorCodeFormsTypeMismatch, field: "city"},
	}

	for _, testCase := range cases {
		t.Run(testCase.name, func(t *testing.T) {
			output := filepath.Join(dir, testCase.name+"_filled.pdf")
			_, fillErr := FillFormFields(context.Background(), input, output, testCase.values, false)
			if fillErr == nil || fillErr.Code != testCase.code {
				t.Fatalf("error = %+v, want %s", fillErr, testCase.code)
			}
			if _, field, _ := strings.Cut(fillErr.Message, `"`); !strings.Contains(field, testCase.field) {
				t.Fatalf("message %q does not name %q", fillErr.Message, testCase.field)
			}
			if _, statErr := os.Stat(output); !os.IsNotExist(statErr) {
				t.Fatalf("an invalid fill wrote %s", output)
			}
		})
	}
}

func TestFormJSONRoundTrip(t *testing.T) {
	dir := t.TempDir()
	input := filepath.Join(dir, "form.pdf")
	sidecar := filepath.Join(dir, "form_form.json")
	output := filepath.Join(dir, "form_filled.pdf")
	writeFormFixturePDF(t, input)

	if err := ExportFormJSON(context.Background(), input, sidecar); err != nil {
		t.Fatalf("export: %v", err)
	}
	raw, err := os.ReadFile(sidecar)
	if err != nil {
		t.Fatalf("read sidecar: %v", err)
	}
	var group map[string]any
	if err := json.Unmarshal(raw, &group); err != nil {
		t.Fatalf("sidecar is not JSON: %v", err)
	}
	if _, ok := group["forms"]; !ok {
		t.Fatalf("sidecar has no forms key: %s", raw)
	}

	values, parseErr := ParseFormJSON(string(raw))
	if parseErr != nil {
		t.Fatalf("parse: %v", parseErr)
	}
	if values["name"] != "Alice" {
		t.Fatalf("round-trip name = %v", values["name"])
	}
	if _, fillErr := FillFormFields(context.Background(), input, output, values, false); fillErr != nil {
		t.Fatalf("fill from round-trip json: %v", fillErr)
	}
}

func TestLockFormFieldsMakesEveryFieldReadOnly(t *testing.T) {
	dir := t.TempDir()
	input := filepath.Join(dir, "form.pdf")
	output := filepath.Join(dir, "form_locked.pdf")
	writeFormFixturePDF(t, input)

	outcome, lockErr := LockFormFields(context.Background(), input, output)
	if lockErr != nil {
		t.Fatalf("lock: %v", lockErr)
	}
	if outcome.LockedCount != 5 {
		t.Fatalf("locked = %d, want 5", outcome.LockedCount)
	}

	fields, listErr := ListFormFields(context.Background(), output)
	if listErr != nil {
		t.Fatalf("re-list: %v", listErr)
	}
	for _, field := range fields {
		if !field.ReadOnly {
			t.Fatalf("field %q is still editable", field.Name)
		}
	}
}

func TestFillFormFieldsCanLockInTheSamePass(t *testing.T) {
	dir := t.TempDir()
	input := filepath.Join(dir, "form.pdf")
	output := filepath.Join(dir, "form_filled.pdf")
	writeFormFixturePDF(t, input)

	if _, fillErr := FillFormFields(context.Background(), input, output, map[string]any{"name": "Carol"}, true); fillErr != nil {
		t.Fatalf("fill: %v", fillErr)
	}
	fields, listErr := ListFormFields(context.Background(), output)
	if listErr != nil {
		t.Fatalf("re-list: %v", listErr)
	}
	for _, field := range fields {
		if !field.ReadOnly {
			t.Fatalf("field %q is still editable after fill+lock", field.Name)
		}
	}
}

func TestFormsRejectEncryptedInput(t *testing.T) {
	dir := t.TempDir()
	plain := filepath.Join(dir, "plain.pdf")
	encrypted := filepath.Join(dir, "encrypted.pdf")
	writeFormFixturePDF(t, plain)

	encryptPDFForTest(t, plain, encrypted, "secret", "secret")

	_, listErr := ListFormFields(context.Background(), encrypted)
	if listErr == nil || listErr.Code != ErrorCodeProtectedInputPDF {
		t.Fatalf("list error = %+v, want %s", listErr, ErrorCodeProtectedInputPDF)
	}
}

func TestDecodeFormValuesCSV(t *testing.T) {
	positional := "name,agree,city\nAlice,true,Paris\nBob,false,Rome\n"
	table, csvErr := DecodeFormValuesCSV(positional)
	if csvErr != nil {
		t.Fatalf("positional csv: %v", csvErr)
	}
	if table.HasFileColumn || len(table.Rows) != 2 {
		t.Fatalf("positional table = %+v", table)
	}
	if table.Rows[0].Values["name"] != "Alice" || table.Rows[1].Values["city"] != "Rome" {
		t.Fatalf("positional values = %+v", table.Rows)
	}

	withFile := "file,name\n/tmp/a.pdf,Alice\n/tmp/b.pdf,\n"
	table, csvErr = DecodeFormValuesCSV(withFile)
	if csvErr != nil {
		t.Fatalf("file csv: %v", csvErr)
	}
	if !table.HasFileColumn || len(table.Rows) != 2 {
		t.Fatalf("file table = %+v", table)
	}
	if _, present := table.Rows[1].Values["name"]; present {
		t.Fatalf("an empty cell must leave the field untouched: %+v", table.Rows[1].Values)
	}

	if _, csvErr := DecodeFormValuesCSV("name\n"); csvErr == nil {
		t.Fatal("expected an error for a CSV without data rows")
	}
	if _, csvErr := DecodeFormValuesCSV(""); csvErr == nil {
		t.Fatal("expected an error for an empty CSV")
	}
}

func writeBlankPagesPDF(t *testing.T, path string, pages int) {
	t.Helper()
	testutil.WriteBlankPDF(t, path, pages)
}

func TestFormPageLimitIsEnforced(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "large.pdf")
	writeBlankPagesPDF(t, path, FormMaxPageCount+1)

	_, listErr := ListFormFields(context.Background(), path)
	if listErr == nil || listErr.Code != ErrorCodeFormsPageLimit {
		t.Fatalf("error = %+v, want %s", listErr, ErrorCodeFormsPageLimit)
	}
}

func TestFormFieldLimitIsEnforced(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "many.pdf")

	doc, err := pdfgen.New(pdfgen.WithUnit(pdfgen.UnitPoint))
	if err != nil {
		t.Fatalf("new many-field document: %v", err)
	}
	if err := doc.SetFont("Helvetica", "", 6); err != nil {
		t.Fatalf("set many-field font: %v", err)
	}
	if err := doc.AddPage(); err != nil {
		t.Fatalf("add many-field page: %v", err)
	}
	for index := 0; index <= FormMaxFieldCount; index++ {
		if err := doc.AddFormField(pdfgen.FormField{
			Name: fmt.Sprintf("f%d", index), Type: pdfgen.FormFieldText,
			X: 10, Y: 20 + float64(index%700), Width: 10, Height: 10,
		}); err != nil {
			t.Fatalf("add form field %d: %v", index, err)
		}
	}
	if err := doc.SaveFile(path); err != nil {
		t.Fatalf("save many-field pdf: %v", err)
	}

	_, listErr := ListFormFields(context.Background(), path)
	if listErr == nil || listErr.Code != ErrorCodeFormsFieldLimit {
		t.Fatalf("error = %+v, want %s", listErr, ErrorCodeFormsFieldLimit)
	}
}
