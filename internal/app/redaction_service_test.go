package app

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"fileforge-desktop/internal/models"
	"fileforge-desktop/internal/pdf/engine"

	"github.com/IvanDec0/go-pdfgen/pdfedit"
	"github.com/IvanDec0/go-pdfgen/pdfgen"
)

func writeRedactionServicePDF(t *testing.T, path string, pages ...string) {
	t.Helper()
	doc, err := pdfgen.New(
		pdfgen.WithUnit(pdfgen.UnitPoint),
		pdfgen.WithPageFormat(pdfgen.PageA4),
		pdfgen.WithDeterministicOutput(true),
		pdfgen.WithCompression(false),
	)
	if err != nil {
		t.Fatalf("create redaction service fixture: %v", err)
	}
	if err := doc.SetFont("Helvetica", "", 12); err != nil {
		t.Fatalf("set fixture font: %v", err)
	}
	for _, text := range pages {
		if err := doc.AddPage(); err != nil {
			t.Fatalf("add fixture page: %v", err)
		}
		doc.Text(50, 100, text)
	}
	if err := doc.SaveFile(path); err != nil {
		t.Fatalf("save fixture: %v", err)
	}
}

func TestRedactionServicePreviewReportsMatchesAndNeverWrites(t *testing.T) {
	dir := t.TempDir()
	input := filepath.Join(dir, "doc.pdf")
	writeRedactionServicePDF(t, input, "Public SECRET value", "KEEP page two")
	before, err := os.ReadFile(input)
	if err != nil {
		t.Fatal(err)
	}
	entriesBefore, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}

	response := NewRedactionService().PreviewRedaction([]string{input}, models.RedactPreviewOptions{
		Terms: "SECRET",
	})
	if !response.Success || response.Error != nil {
		t.Fatalf("response = %+v", response)
	}
	if len(response.Results) != 1 {
		t.Fatalf("results = %+v", response.Results)
	}
	result := response.Results[0]
	if result.Error != nil {
		t.Fatalf("file error = %+v", result.Error)
	}
	if result.PageCount != 2 || result.TargetCount != 1 || result.MatchCount != 1 || result.Truncated {
		t.Fatalf("result counts = %+v", result)
	}
	if len(result.Matches) != 1 || result.Matches[0].Page != 1 || result.Matches[0].Text != "SECRET" {
		t.Fatalf("matches = %+v", result.Matches)
	}
	if result.Matches[0].X2 <= result.Matches[0].X1 || result.Matches[0].Y2 <= result.Matches[0].Y1 {
		t.Fatalf("match bounds = %+v", result.Matches[0])
	}
	if len(result.Pages) != 1 || result.Pages[0] != 1 {
		t.Fatalf("pages = %v", result.Pages)
	}

	after, _ := os.ReadFile(input)
	if !bytes.Equal(before, after) {
		t.Fatal("preview modified the input")
	}
	entriesAfter, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	if len(entriesAfter) != len(entriesBefore) {
		t.Fatalf("preview wrote files: before=%d after=%d", len(entriesBefore), len(entriesAfter))
	}
}

func TestRedactionServicePreviewNoMatchesAndBounds(t *testing.T) {
	dir := t.TempDir()
	input := filepath.Join(dir, "repeated.pdf")
	writeRedactionServicePDF(t, input, strings.Repeat("SECRET ", 250))

	noMatch := NewRedactionService().PreviewRedaction([]string{input}, models.RedactPreviewOptions{Terms: "MISSING"})
	if !noMatch.Success || len(noMatch.Results) != 1 {
		t.Fatalf("no-match response = %+v", noMatch)
	}
	if noMatch.Results[0].MatchCount != 0 || len(noMatch.Results[0].Matches) != 0 || noMatch.Results[0].Error != nil {
		t.Fatalf("no-match result = %+v", noMatch.Results[0])
	}

	bounded := NewRedactionService().PreviewRedaction([]string{input}, models.RedactPreviewOptions{Terms: "SECRET"})
	if !bounded.Success || len(bounded.Results) != 1 {
		t.Fatalf("bounded response = %+v", bounded)
	}
	result := bounded.Results[0]
	if result.MatchCount != 250 || !result.Truncated || len(result.Matches) != engine.RedactPreviewMaxMatches {
		t.Fatalf("bounded result = %+v (matches=%d)", result, len(result.Matches))
	}
	foundTruncatedWarning := false
	for _, warning := range result.Warnings {
		if strings.Contains(warning, "Only the first") {
			foundTruncatedWarning = true
		}
	}
	if !foundTruncatedWarning {
		t.Fatalf("warnings = %v", result.Warnings)
	}

	longTerm := strings.Repeat("A", 150)
	longInput := filepath.Join(dir, "long.pdf")
	writeRedactionServicePDF(t, longInput, longTerm)
	long := NewRedactionService().PreviewRedaction([]string{longInput}, models.RedactPreviewOptions{Terms: longTerm})
	if !long.Success || len(long.Results) != 1 || long.Results[0].MatchCount != 1 {
		t.Fatalf("long response = %+v", long)
	}
	matchText := long.Results[0].Matches[0].Text
	if !strings.HasSuffix(matchText, "...") || len([]rune(matchText)) != 123 {
		t.Fatalf("snippet = %q (runes=%d)", matchText, len([]rune(matchText)))
	}
}

func TestRedactionServicePreviewErrorsAreTyped(t *testing.T) {
	dir := t.TempDir()
	input := filepath.Join(dir, "doc.pdf")
	writeRedactionServicePDF(t, input, "SECRET KEEP")

	service := NewRedactionService()

	invalid := service.PreviewRedaction([]string{input}, models.RedactPreviewOptions{Terms: "(", UseRegex: true})
	if invalid.Success || invalid.Error == nil || invalid.Error.Code != engine.ErrorCodeRedactInvalidTarget {
		t.Fatalf("invalid regex response = %+v", invalid)
	}
	missingTargets := service.PreviewRedaction([]string{input}, models.RedactPreviewOptions{})
	if missingTargets.Success || missingTargets.Error == nil || missingTargets.Error.Code != engine.ErrorCodeRedactInvalidOptions {
		t.Fatalf("missing targets response = %+v", missingTargets)
	}

	plain := filepath.Join(dir, "plain.pdf")
	encrypted := filepath.Join(dir, "encrypted.pdf")
	writeRedactionServicePDF(t, plain, "SECRET")
	doc, err := pdfedit.OpenFile(plain)
	if err != nil {
		t.Fatal(err)
	}
	permissions := pdfedit.DefaultPermissions()
	if err := doc.Encrypt(pdfedit.EncryptionOptions{
		UserPassword: "secret", OwnerPassword: "secret", Algorithm: "aes-256", Permissions: &permissions,
	}); err != nil {
		t.Fatal(err)
	}
	if err := doc.Save(encrypted, pdfedit.SaveOptions{}); err != nil {
		t.Fatal(err)
	}

	response := service.PreviewRedaction([]string{encrypted, filepath.Join(dir, "missing.pdf"), input}, models.RedactPreviewOptions{Terms: "SECRET"})
	if !response.Success || len(response.Results) != 3 {
		t.Fatalf("batch response = %+v", response)
	}
	if response.Results[0].Error == nil || response.Results[0].Error.Code != engine.ErrorCodeRedactEncrypted {
		t.Fatalf("encrypted result = %+v", response.Results[0])
	}
	if response.Results[1].Error == nil || response.Results[1].Error.Code != engine.ErrorCodeInvalidInputPDF {
		t.Fatalf("missing result = %+v", response.Results[1])
	}
	if response.Results[2].Error != nil || response.Results[2].MatchCount != 1 {
		t.Fatalf("valid result = %+v", response.Results[2])
	}
}

func TestAppBundleExposesRedactionService(t *testing.T) {
	a := newTestApp(t)
	if a.Redaction == nil {
		t.Fatal("Redaction service is not wired into the app bundle")
	}
}
