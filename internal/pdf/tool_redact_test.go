package pdf

import (
	"bytes"
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"fileforge-desktop/internal/models"
	"fileforge-desktop/internal/pdf/engine"

	"github.com/IvanDec0/go-pdfgen/pdfedit"
	"github.com/IvanDec0/go-pdfgen/pdfgen"
)

func redactToolRequest(mode string, inputs []string, options map[string]any) models.JobRequest {
	return models.JobRequest{
		ToolID:     ToolIDPDFRedact,
		Mode:       mode,
		InputPaths: inputs,
		Options:    options,
	}
}

func writeRedactToolTextPDF(t *testing.T, path string, pages ...string) {
	t.Helper()
	doc, err := pdfgen.New(
		pdfgen.WithUnit(pdfgen.UnitPoint),
		pdfgen.WithPageFormat(pdfgen.PageA4),
		pdfgen.WithDeterministicOutput(true),
		pdfgen.WithCompression(false),
	)
	if err != nil {
		t.Fatalf("create redact tool fixture: %v", err)
	}
	if err := doc.SetFont("Helvetica", "", 12); err != nil {
		t.Fatalf("set redact tool fixture font: %v", err)
	}
	for _, text := range pages {
		if err := doc.AddPage(); err != nil {
			t.Fatalf("add redact tool fixture page: %v", err)
		}
		doc.Text(50, 100, text)
	}
	if err := doc.SaveFile(path); err != nil {
		t.Fatalf("save redact tool fixture: %v", err)
	}
}

func redactToolPageTexts(t *testing.T, path string) []string {
	t.Helper()
	doc, err := pdfedit.OpenFile(path)
	if err != nil {
		t.Fatalf("open %s: %v", filepath.Base(path), err)
	}
	pages, err := doc.ExtractText(pdfedit.TextOptions{})
	if err != nil {
		t.Fatalf("extract %s: %v", filepath.Base(path), err)
	}
	texts := make([]string, len(pages))
	for index, page := range pages {
		texts[index] = page.Text
	}
	return texts
}

func TestRedactToolManifest(t *testing.T) {
	manifest := NewRedactTool().Manifest()
	if manifest.ToolID != ToolIDPDFRedact || manifest.Domain != "pdf" {
		t.Fatalf("unexpected manifest: %+v", manifest)
	}
	if !manifest.SupportsSingle || !manifest.SupportsBatch {
		t.Fatal("expected redaction to support single and batch")
	}
	if len(manifest.InputExtensions) != 1 || manifest.InputExtensions[0] != "pdf" {
		t.Fatalf("input extensions = %v", manifest.InputExtensions)
	}
	if len(manifest.OutputExtensions) != 1 || manifest.OutputExtensions[0] != "pdf" {
		t.Fatalf("output extensions = %v", manifest.OutputExtensions)
	}
}

func TestRedactToolPlanNamesOutputAndValidatesOptions(t *testing.T) {
	dir := t.TempDir()
	input := filepath.Join(dir, "doc.pdf")
	writeRedactToolTextPDF(t, input, "SECRET KEEP")

	tool := NewRedactTool()
	plan, planErr := tool.Plan(context.Background(), redactToolRequest("single", []string{input}, map[string]any{
		"terms": "SECRET",
		"pages": "1",
	}))
	if planErr != nil {
		t.Fatalf("plan: %v", planErr)
	}
	want := filepath.Join(dir, "doc_redacted.pdf")
	if len(plan.Outputs) != 1 || plan.Outputs[0].OutputPath != want {
		t.Fatalf("outputs = %+v, want %q", plan.Outputs, want)
	}
	if _, statErr := os.Stat(want); !os.IsNotExist(statErr) {
		t.Fatalf("plan must not create outputs: %v", statErr)
	}
	if plan.EffectiveOptions["terms"] != "SECRET" || plan.EffectiveOptions["useRegex"] != false {
		t.Fatalf("effective options = %+v", plan.EffectiveOptions)
	}
	if !strings.Contains(strings.Join(plan.Warnings, "\n"), "irreversible") {
		t.Fatalf("warnings = %v, want irreversible notice", plan.Warnings)
	}

	invalidCases := []struct {
		name     string
		options  map[string]any
		wantCode string
	}{
		{name: "unknown option", options: map[string]any{"terms": "A", "password": "x"}, wantCode: engine.ErrorCodeRedactInvalidOptions},
		{name: "wrong type", options: map[string]any{"terms": 42}, wantCode: engine.ErrorCodeRedactInvalidOptions},
		{name: "no targets", options: map[string]any{}, wantCode: engine.ErrorCodeRedactInvalidOptions},
		{name: "invalid regex", options: map[string]any{"terms": "(", "useRegex": true}, wantCode: engine.ErrorCodeRedactInvalidTarget},
		{name: "invalid region", options: map[string]any{"regions": "1,10,20,0,30"}, wantCode: engine.ErrorCodeRedactInvalidTarget},
		{name: "invalid pages", options: map[string]any{"terms": "A", "pages": "1-"}, wantCode: engine.ErrorCodeRedactInvalidOptions},
	}
	for _, tt := range invalidCases {
		t.Run(tt.name, func(t *testing.T) {
			_, planErr := tool.Plan(context.Background(), redactToolRequest("single", []string{input}, tt.options))
			if planErr == nil || planErr.DetailCode != tt.wantCode {
				t.Fatalf("plan error = %+v, want %s", planErr, tt.wantCode)
			}
			if _, statErr := os.Stat(want); !os.IsNotExist(statErr) {
				t.Fatalf("failed plan must not create output: %v", statErr)
			}
		})
	}
}

func TestRedactToolExecuteTermRedactionAndInputUntouched(t *testing.T) {
	dir := t.TempDir()
	input := filepath.Join(dir, "doc.pdf")
	writeRedactToolTextPDF(t, input, "SOURCE-01 KEEP1", "SOURCE-02 KEEP2")
	before := fileSHA256(t, input)

	tool := NewRedactTool()
	item, execErr := tool.ExecuteSingle(context.Background(), redactToolRequest("single", []string{input}, map[string]any{
		"terms": "SOURCE-01",
	}))
	if execErr != nil {
		t.Fatalf("execute: %v", execErr)
	}
	wantOutput := filepath.Join(dir, "doc_redacted.pdf")
	if !item.Success || item.OutputPath != wantOutput || item.OutputCount != 1 {
		t.Fatalf("item = %+v", item)
	}
	if item.Details["pages"] != 2 || item.Details["targets"] != 1 || item.Details["matched"] != 1 {
		t.Fatalf("details counts = %+v", item.Details)
	}
	if item.Details["glyphsRemoved"] != len("SOURCE-01") || item.Details["verified"] != true {
		t.Fatalf("details = %+v", item.Details)
	}
	verification, ok := item.Details["verification"].(map[string]any)
	if !ok || verification["passed"] != true || verification["textTargetsAbsent"] != true || verification["sanitizationVerified"] != true {
		t.Fatalf("verification details = %+v", item.Details["verification"])
	}
	if after := fileSHA256(t, input); after != before {
		t.Fatalf("input changed: %s -> %s", before, after)
	}
	texts := redactToolPageTexts(t, wantOutput)
	if strings.Contains(texts[0], "SOURCE-01") || !strings.Contains(texts[0], "KEEP1") || !strings.Contains(texts[1], "SOURCE-02") {
		t.Fatalf("output texts = %q", texts)
	}
	outputBytes, err := os.ReadFile(wantOutput)
	if err != nil {
		t.Fatal(err)
	}
	if bytes.Contains(outputBytes, []byte("SOURCE-01")) {
		t.Fatal("output bytes still contain the redacted term")
	}
	validatePDFForTool(t, wantOutput)
}

func TestRedactToolRegexPagesAndRegions(t *testing.T) {
	t.Run("regex with page filter", func(t *testing.T) {
		dir := t.TempDir()
		input := filepath.Join(dir, "regex.pdf")
		writeRedactToolTextPDF(t, input, "ID SECRET-123", "ID SECRET-456")
		item, execErr := NewRedactTool().ExecuteSingle(context.Background(), redactToolRequest("single", []string{input}, map[string]any{
			"terms":    `SECRET-\d+`,
			"useRegex": true,
			"pages":    "1",
		}))
		if execErr != nil {
			t.Fatalf("execute: %v", execErr)
		}
		if !item.Success {
			t.Fatalf("item = %+v", item)
		}
		texts := redactToolPageTexts(t, item.OutputPath)
		if strings.Contains(texts[0], "SECRET-123") || !strings.Contains(texts[1], "SECRET-456") {
			t.Fatalf("output texts = %q", texts)
		}
		if item.Details["matched"] != 1 || item.Details["targets"] != 1 {
			t.Fatalf("details = %+v", item.Details)
		}
	})

	t.Run("region target", func(t *testing.T) {
		dir := t.TempDir()
		input := filepath.Join(dir, "region.pdf")
		writeRedactToolTextPDF(t, input, "REGIONTARGET KEEP")
		doc, err := pdfedit.OpenFile(input)
		if err != nil {
			t.Fatal(err)
		}
		pages, err := doc.ExtractText(pdfedit.TextOptions{})
		if err != nil {
			t.Fatal(err)
		}
		glyphCount := len("REGIONTARGET")
		bounds := pages[0].Glyphs[0].Bounds()
		for _, glyph := range pages[0].Glyphs[:glyphCount] {
			glyphBounds := glyph.Bounds()
			bounds.X1 = min(bounds.X1, glyphBounds.X1)
			bounds.Y1 = min(bounds.Y1, glyphBounds.Y1)
			bounds.X2 = max(bounds.X2, glyphBounds.X2)
			bounds.Y2 = max(bounds.Y2, glyphBounds.Y2)
		}
		region := fmt.Sprintf("1,%.4f,%.4f,%.4f,%.4f", bounds.X1, bounds.Y1, bounds.Width(), bounds.Height())
		item, execErr := NewRedactTool().ExecuteSingle(context.Background(), redactToolRequest("single", []string{input}, map[string]any{
			"regions": region,
		}))
		if execErr != nil {
			t.Fatalf("execute: %v", execErr)
		}
		if !item.Success || item.Details["targets"] != 1 {
			t.Fatalf("item = %+v", item)
		}
		texts := redactToolPageTexts(t, item.OutputPath)
		if strings.Contains(texts[0], "REGIONTARGET") || !strings.Contains(texts[0], "KEEP") {
			t.Fatalf("output text = %q", texts[0])
		}
	})
}

func TestRedactToolCollisionSafeAndNeverOverwrites(t *testing.T) {
	dir := t.TempDir()
	input := filepath.Join(dir, "doc.pdf")
	writeRedactToolTextPDF(t, input, "SECRET KEEP")
	existing := filepath.Join(dir, "doc_redacted.pdf")
	if err := os.WriteFile(existing, []byte("existing-output"), 0o644); err != nil {
		t.Fatal(err)
	}
	before := fileSHA256(t, input)

	tool := NewRedactTool()
	plan, planErr := tool.Plan(context.Background(), redactToolRequest("single", []string{input}, map[string]any{"terms": "SECRET"}))
	if planErr != nil {
		t.Fatalf("plan: %v", planErr)
	}
	wantAdjusted := filepath.Join(dir, "doc_redacted-2.pdf")
	if plan.Outputs[0].OutputPath != wantAdjusted || !plan.Outputs[0].Adjusted || len(plan.Outputs[0].Warnings) == 0 {
		t.Fatalf("planned output = %+v, want adjusted %q", plan.Outputs[0], wantAdjusted)
	}

	item, execErr := tool.ExecuteSingle(context.Background(), redactToolRequest("single", []string{input}, map[string]any{"terms": "SECRET"}))
	if execErr != nil {
		t.Fatalf("execute: %v", execErr)
	}
	if item.OutputPath != wantAdjusted {
		t.Fatalf("item output = %q, want %q", item.OutputPath, wantAdjusted)
	}
	existingContent, err := os.ReadFile(existing)
	if err != nil || string(existingContent) != "existing-output" {
		t.Fatalf("existing output changed: %q (%v)", existingContent, err)
	}
	if after := fileSHA256(t, input); after != before {
		t.Fatal("input changed during collision-safe redaction")
	}
}

func TestRedactToolZeroMatchAndBatchPartialSuccess(t *testing.T) {
	dir := t.TempDir()
	matchInput := filepath.Join(dir, "match.pdf")
	noMatchInput := filepath.Join(dir, "nomatch.pdf")
	writeRedactToolTextPDF(t, matchInput, "SECRET KEEP")
	writeRedactToolTextPDF(t, noMatchInput, "KEEP ONLY")
	noMatchBefore, err := os.ReadFile(noMatchInput)
	if err != nil {
		t.Fatal(err)
	}

	tool := NewRedactTool()
	singleItem, singleErr := tool.ExecuteSingle(context.Background(), redactToolRequest("single", []string{noMatchInput}, map[string]any{"terms": "SECRET"}))
	if singleErr == nil || singleErr.DetailCode != engine.ErrorCodeRedactNoMatches {
		t.Fatalf("single error = %+v, want %s", singleErr, engine.ErrorCodeRedactNoMatches)
	}
	if singleItem.Success || singleItem.Error == nil || singleItem.Error.DetailCode != engine.ErrorCodeRedactNoMatches {
		t.Fatalf("single item = %+v", singleItem)
	}
	if _, statErr := os.Stat(filepath.Join(dir, "nomatch_redacted.pdf")); !os.IsNotExist(statErr) {
		t.Fatalf("failed item published an output: %v", statErr)
	}

	items, batchErr := tool.ExecuteBatch(context.Background(), redactToolRequest("batch", []string{matchInput, noMatchInput}, map[string]any{"terms": "SECRET"}), nil)
	if batchErr == nil || batchErr.DetailCode != engine.ErrorCodeRedactFailed {
		t.Fatalf("batch error = %+v", batchErr)
	}
	if len(items) != 2 {
		t.Fatalf("items = %+v", items)
	}
	if !items[0].Success || items[0].Error != nil || items[0].OutputPath != filepath.Join(dir, "match_redacted.pdf") {
		t.Fatalf("success item = %+v", items[0])
	}
	if items[1].Success || items[1].Error == nil || items[1].Error.DetailCode != engine.ErrorCodeRedactNoMatches {
		t.Fatalf("failed item = %+v", items[1])
	}
	if _, statErr := os.Stat(items[0].OutputPath); statErr != nil {
		t.Fatalf("success output missing: %v", statErr)
	}
	if _, statErr := os.Stat(items[1].OutputPath); !os.IsNotExist(statErr) {
		t.Fatalf("failed item output exists: %v", statErr)
	}
	noMatchAfter, _ := os.ReadFile(noMatchInput)
	if !bytes.Equal(noMatchBefore, noMatchAfter) {
		t.Fatal("failed batch item modified its input")
	}
}

func TestRedactToolEncryptedAndInvalidInputAreTyped(t *testing.T) {
	dir := t.TempDir()
	plain := filepath.Join(dir, "plain.pdf")
	encrypted := filepath.Join(dir, "encrypted.pdf")
	writeRedactToolTextPDF(t, plain, "SECRET KEEP")
	encryptPDFForTool(t, plain, encrypted, "user-secret", "owner-secret")

	tool := NewRedactTool()
	item, execErr := tool.ExecuteSingle(context.Background(), redactToolRequest("single", []string{encrypted}, map[string]any{"terms": "SECRET"}))
	if execErr == nil || execErr.DetailCode != engine.ErrorCodeRedactEncrypted {
		t.Fatalf("encrypted error = %+v, want %s", execErr, engine.ErrorCodeRedactEncrypted)
	}
	if item.Success || item.Error == nil || item.Error.DetailCode != engine.ErrorCodeRedactEncrypted {
		t.Fatalf("encrypted item = %+v", item)
	}
	if _, statErr := os.Stat(filepath.Join(dir, "encrypted_redacted.pdf")); !os.IsNotExist(statErr) {
		t.Fatalf("encrypted redaction published output: %v", statErr)
	}

	missing := filepath.Join(dir, "missing.pdf")
	_, planErr := tool.Plan(context.Background(), redactToolRequest("single", []string{missing}, map[string]any{"terms": "SECRET"}))
	if planErr == nil || planErr.DetailCode != engine.ErrorCodeInvalidInputPDF {
		t.Fatalf("missing input plan error = %+v, want %s", planErr, engine.ErrorCodeInvalidInputPDF)
	}
}
