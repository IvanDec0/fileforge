package engine

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/IvanDec0/go-pdfgen/pdfedit"
	"github.com/IvanDec0/go-pdfgen/pdfgen"
)

func writeRedactTextPDF(t *testing.T, path string, pageTexts ...string) {
	t.Helper()
	doc, err := pdfgen.New(
		pdfgen.WithUnit(pdfgen.UnitPoint),
		pdfgen.WithPageFormat(pdfgen.PageA4),
		pdfgen.WithDeterministicOutput(true),
		pdfgen.WithCompression(false),
	)
	if err != nil {
		t.Fatalf("create redact fixture: %v", err)
	}
	if err := doc.SetFont("Helvetica", "", 12); err != nil {
		t.Fatalf("set redact fixture font: %v", err)
	}
	for _, text := range pageTexts {
		if err := doc.AddPage(); err != nil {
			t.Fatalf("add redact fixture page: %v", err)
		}
		doc.Text(50, 100, text)
	}
	if err := doc.SaveFile(path); err != nil {
		t.Fatalf("save redact fixture: %v", err)
	}
}

func writeRedactRichPDF(t *testing.T, path string) {
	t.Helper()
	doc, err := pdfgen.New(
		pdfgen.WithUnit(pdfgen.UnitPoint),
		pdfgen.WithPageFormat(pdfgen.PageA4),
		pdfgen.WithDeterministicOutput(true),
		pdfgen.WithCompression(false),
	)
	if err != nil {
		t.Fatalf("create rich redact fixture: %v", err)
	}
	doc.SetTitle("TITLE_SENTINEL")
	doc.SetAuthor("AUTHOR_SENTINEL")
	if err := doc.SetFont("Helvetica", "", 12); err != nil {
		t.Fatalf("set rich fixture font: %v", err)
	}
	if err := doc.AddPage(); err != nil {
		t.Fatalf("add rich fixture page: %v", err)
	}
	doc.Text(50, 100, "Public SECRET value")
	if err := doc.AddAnnotation(pdfgen.Annotation{
		Type: pdfgen.AnnotationText, X: 40, Y: 140, Width: 20, Height: 20,
		Contents: "ANNOT_SENTINEL", Title: "ANNOT_AUTHOR",
	}); err != nil {
		t.Fatalf("add rich fixture annotation: %v", err)
	}
	if err := doc.AddFormField(pdfgen.FormField{
		Name: "FIELD_SENTINEL", Type: pdfgen.FormFieldText,
		X: 50, Y: 200, Width: 120, Height: 20, Value: "FIELD_VALUE_SENTINEL",
	}); err != nil {
		t.Fatalf("add rich fixture form: %v", err)
	}
	if err := doc.AddAttachment(pdfgen.Attachment{
		Name: "ATTACH_SENTINEL.txt", MIMEType: "text/plain",
		Data: []byte("ATTACH_CONTENT_SENTINEL"),
	}); err != nil {
		t.Fatalf("add rich fixture attachment: %v", err)
	}
	if err := doc.AddPage(); err != nil {
		t.Fatalf("add rich fixture page 2: %v", err)
	}
	doc.Text(50, 100, "KEEP page two")
	if err := doc.SaveFile(path); err != nil {
		t.Fatalf("save rich redact fixture: %v", err)
	}
}

func redactFixtureText(t *testing.T, path string) []string {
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

func TestRedactPDFTermRemovesContentAndSanitizes(t *testing.T) {
	dir := t.TempDir()
	input := filepath.Join(dir, "doc.pdf")
	output := filepath.Join(dir, "doc_redacted.pdf")
	writeRedactRichPDF(t, input)
	before, err := os.ReadFile(input)
	if err != nil {
		t.Fatalf("read input: %v", err)
	}

	outcome, redactErr := RedactPDF(context.Background(), input, output, RedactOptions{Terms: "SECRET"})
	if redactErr != nil {
		t.Fatalf("RedactPDF: %v", redactErr)
	}
	if !outcome.Report.Verified || !outcome.Report.Verification.Passed {
		t.Fatalf("verification = %+v", outcome.Report.Verification)
	}
	if outcome.PageCount != 2 || outcome.TargetCount != 1 || outcome.Matched != 1 {
		t.Fatalf("outcome counts = %+v", outcome)
	}
	if outcome.Report.GlyphsRemoved != len("SECRET") {
		t.Fatalf("glyphs removed = %d, want %d", outcome.Report.GlyphsRemoved, len("SECRET"))
	}
	if outcome.Report.RemovedAnnotations == 0 || outcome.Report.RemovedFormFields == 0 || outcome.Report.RemovedAttachments != 1 {
		t.Fatalf("sanitization counts = %+v", outcome.Report)
	}
	if outcome.SecondaryTextCheck != "not-applicable" && outcome.SecondaryTextCheck != "passed" && outcome.SecondaryTextCheck != "skipped" {
		t.Fatalf("secondary check = %q", outcome.SecondaryTextCheck)
	}

	afterInput, err := os.ReadFile(input)
	if err != nil {
		t.Fatalf("read input after: %v", err)
	}
	if !bytes.Equal(before, afterInput) {
		t.Fatal("input PDF was modified")
	}
	outputBytes, err := os.ReadFile(output)
	if err != nil {
		t.Fatalf("read output: %v", err)
	}
	for _, sentinel := range []string{
		"SECRET", "TITLE_SENTINEL", "AUTHOR_SENTINEL", "ANNOT_SENTINEL",
		"FIELD_SENTINEL", "FIELD_VALUE_SENTINEL", "ATTACH_SENTINEL", "ATTACH_CONTENT_SENTINEL",
	} {
		if bytes.Contains(outputBytes, []byte(sentinel)) {
			t.Fatalf("output bytes still contain %q", sentinel)
		}
	}
	texts := redactFixtureText(t, output)
	if strings.Contains(texts[0], "SECRET") || !strings.Contains(texts[0], "Public") || texts[1] != "KEEP page two" {
		t.Fatalf("output texts = %q", texts)
	}
}

func TestRedactPDFRegexAndPagesFilter(t *testing.T) {
	t.Run("regex removes matches", func(t *testing.T) {
		dir := t.TempDir()
		input := filepath.Join(dir, "regex.pdf")
		output := filepath.Join(dir, "regex_redacted.pdf")
		writeRedactTextPDF(t, input, "ID SECRET-123 KEEP")

		outcome, redactErr := RedactPDF(context.Background(), input, output, RedactOptions{
			Terms:    `SECRET-\d+`,
			UseRegex: true,
		})
		if redactErr != nil {
			t.Fatalf("RedactPDF: %v", redactErr)
		}
		if outcome.Report.GlyphsRemoved != len("SECRET-123") || !outcome.Report.Verified {
			t.Fatalf("outcome = %+v", outcome)
		}
		texts := redactFixtureText(t, output)
		if strings.Contains(texts[0], "SECRET-123") || !strings.Contains(texts[0], "KEEP") {
			t.Fatalf("output text = %q", texts[0])
		}
		out, err := os.ReadFile(output)
		if err != nil {
			t.Fatal(err)
		}
		if bytes.Contains(out, []byte("SECRET-123")) {
			t.Fatal("output bytes still contain the regex match")
		}
	})

	t.Run("pages filter expands only selected pages", func(t *testing.T) {
		dir := t.TempDir()
		input := filepath.Join(dir, "pages.pdf")
		output := filepath.Join(dir, "pages_redacted.pdf")
		writeRedactTextPDF(t, input, "SECRET KEEP1", "SECRET KEEP2")

		outcome, redactErr := RedactPDF(context.Background(), input, output, RedactOptions{
			Terms: "SECRET",
			Pages: "2",
		})
		if redactErr != nil {
			t.Fatalf("RedactPDF: %v", redactErr)
		}
		if outcome.TargetCount != 1 || outcome.Matched != 1 || outcome.Report.GlyphsRemoved != len("SECRET") {
			t.Fatalf("outcome = %+v", outcome)
		}
		texts := redactFixtureText(t, output)
		if !strings.Contains(texts[0], "SECRET") {
			t.Fatalf("non-targeted page 1 changed: %q", texts[0])
		}
		if strings.Contains(texts[1], "SECRET") || !strings.Contains(texts[1], "KEEP2") {
			t.Fatalf("targeted page 2 = %q", texts[1])
		}
	})
}

func TestRedactPDFRegionRemovesGlyphs(t *testing.T) {
	dir := t.TempDir()
	input := filepath.Join(dir, "region.pdf")
	output := filepath.Join(dir, "region_redacted.pdf")
	writeRedactTextPDF(t, input, "REGIONTARGET KEEP")

	doc, err := pdfedit.OpenFile(input)
	if err != nil {
		t.Fatal(err)
	}
	pages, err := doc.ExtractText(pdfedit.TextOptions{})
	if err != nil {
		t.Fatal(err)
	}
	glyphCount := len("REGIONTARGET")
	if len(pages[0].Glyphs) < glyphCount {
		t.Fatalf("fixture glyphs = %d", len(pages[0].Glyphs))
	}
	bounds := pages[0].Glyphs[0].Bounds()
	for _, glyph := range pages[0].Glyphs[:glyphCount] {
		glyphBounds := glyph.Bounds()
		bounds.X1 = min(bounds.X1, glyphBounds.X1)
		bounds.Y1 = min(bounds.Y1, glyphBounds.Y1)
		bounds.X2 = max(bounds.X2, glyphBounds.X2)
		bounds.Y2 = max(bounds.Y2, glyphBounds.Y2)
	}
	region := fmt.Sprintf("1,%.4f,%.4f,%.4f,%.4f", bounds.X1, bounds.Y1, bounds.Width(), bounds.Height())

	outcome, redactErr := RedactPDF(context.Background(), input, output, RedactOptions{Regions: region})
	if redactErr != nil {
		t.Fatalf("RedactPDF: %v", redactErr)
	}
	if !outcome.Report.Verified || outcome.Report.GlyphsRemoved < glyphCount {
		t.Fatalf("outcome = %+v", outcome)
	}
	if outcome.Matched == 0 {
		t.Fatalf("expected preview glyph matches, got %+v", outcome)
	}
	texts := redactFixtureText(t, output)
	if strings.Contains(texts[0], "REGIONTARGET") || !strings.Contains(texts[0], "KEEP") {
		t.Fatalf("output text = %q", texts[0])
	}
	for _, warning := range outcome.Warnings {
		if strings.Contains(warning, "No page content intersected") {
			t.Fatalf("unexpected empty-region warning: %v", outcome.Warnings)
		}
	}
}

func TestRedactPDFZeroMatchPolicy(t *testing.T) {
	dir := t.TempDir()
	input := filepath.Join(dir, "zero.pdf")
	writeRedactTextPDF(t, input, "KEEP only")
	before, err := os.ReadFile(input)
	if err != nil {
		t.Fatal(err)
	}

	output := filepath.Join(dir, "zero_redacted.pdf")
	_, redactErr := RedactPDF(context.Background(), input, output, RedactOptions{Terms: "DOES-NOT-EXIST"})
	if redactErr == nil || redactErr.Code != ErrorCodeRedactNoMatches {
		t.Fatalf("error = %+v, want %s", redactErr, ErrorCodeRedactNoMatches)
	}
	if _, statErr := os.Stat(output); !os.IsNotExist(statErr) {
		t.Fatalf("zero-match redaction must not publish output: %v", statErr)
	}
	after, _ := os.ReadFile(input)
	if !bytes.Equal(before, after) {
		t.Fatal("input changed on zero-match failure")
	}

	emptyOutput := filepath.Join(dir, "empty_redacted.pdf")
	outcome, emptyErr := RedactPDF(context.Background(), input, emptyOutput, RedactOptions{Regions: "1,400,600,20,20"})
	if emptyErr != nil {
		t.Fatalf("region-only redaction: %v", emptyErr)
	}
	if !outcome.Report.Verified {
		t.Fatalf("report = %+v", outcome.Report)
	}
	foundWarning := false
	for _, warning := range outcome.Warnings {
		if strings.Contains(warning, "No page content intersected") {
			foundWarning = true
		}
	}
	if !foundWarning {
		t.Fatalf("expected empty-region warning, got %v", outcome.Warnings)
	}
	if _, statErr := os.Stat(emptyOutput); statErr != nil {
		t.Fatalf("region-only output missing: %v", statErr)
	}
}

func streamRedactObject(data string) string {
	return fmt.Sprintf("<< /Length %d >>\nstream\n%s\nendstream", len(data), data)
}

func buildRedactManualPDF(t *testing.T, objects map[int]string, root int) []byte {
	t.Helper()
	maxObject := 0
	for number := range objects {
		if number > maxObject {
			maxObject = number
		}
	}
	var builder strings.Builder
	builder.WriteString("%PDF-1.7\n")
	offsets := make([]int, maxObject+1)
	for number := 1; number <= maxObject; number++ {
		body, ok := objects[number]
		if !ok {
			t.Fatalf("manual PDF missing object %d", number)
		}
		offsets[number] = builder.Len()
		fmt.Fprintf(&builder, "%d 0 obj\n%s\nendobj\n", number, body)
	}
	xrefOffset := builder.Len()
	fmt.Fprintf(&builder, "xref\n0 %d\n0000000000 65535 f \n", maxObject+1)
	for number := 1; number <= maxObject; number++ {
		fmt.Fprintf(&builder, "%010d 00000 n \n", offsets[number])
	}
	fmt.Fprintf(&builder, "trailer\n<< /Size %d /Root %d 0 R >>\nstartxref\n%d\n%%%%EOF\n", maxObject+1, root, xrefOffset)
	return []byte(builder.String())
}

func writeHiddenOCGPDF(t *testing.T, path string) {
	t.Helper()
	content := "BT /F1 12 Tf 1 0 0 1 50 700 Tm (KEEP VISIBLE) Tj ET\n" +
		"/OC /MC0 BDC BT /F1 12 Tf 1 0 0 1 50 650 Tm (HIDDENSECRET) Tj ET EMC"
	objects := map[int]string{
		1: "<< /Type /Catalog /Pages 2 0 R /OCProperties << /OCGs [5 0 R] /D << /BaseState /ON /ON [] /OFF [5 0 R] >> >> >>",
		2: "<< /Type /Pages /Kids [3 0 R] /Count 1 >>",
		3: "<< /Type /Page /Parent 2 0 R /MediaBox [0 0 612 792] /Resources << /Font << /F1 4 0 R >> /Properties << /MC0 5 0 R >> >> /Contents 6 0 R >>",
		4: "<< /Type /Font /Subtype /Type1 /BaseFont /Helvetica >>",
		5: "<< /Type /OCG /Name (Hidden) >>",
		6: streamRedactObject(content),
	}
	if err := os.WriteFile(path, buildRedactManualPDF(t, objects, 1), 0o644); err != nil {
		t.Fatalf("write hidden OCG fixture: %v", err)
	}
}

func TestRedactPDFOptionalContentPolicy(t *testing.T) {
	dir := t.TempDir()
	input := filepath.Join(dir, "hidden-ocg.pdf")
	writeHiddenOCGPDF(t, input)
	before, err := os.ReadFile(input)
	if err != nil {
		t.Fatal(err)
	}

	output := filepath.Join(dir, "hidden_redacted.pdf")
	_, refuseErr := RedactPDF(context.Background(), input, output, RedactOptions{Terms: "HIDDENSECRET"})
	if refuseErr == nil || refuseErr.Code != ErrorCodeRedactOptionalContent {
		t.Fatalf("default policy error = %+v, want %s", refuseErr, ErrorCodeRedactOptionalContent)
	}
	if _, statErr := os.Stat(output); !os.IsNotExist(statErr) {
		t.Fatal("refused redaction must not publish output")
	}

	outcome, stripErr := RedactPDF(context.Background(), input, output, RedactOptions{
		Terms:             "HIDDENSECRET",
		StripHiddenLayers: true,
	})
	if stripErr != nil {
		t.Fatalf("strip hidden layers: %v", stripErr)
	}
	if !outcome.Report.Verified || outcome.Report.HiddenLayersStripped == 0 {
		t.Fatalf("outcome = %+v", outcome)
	}
	outBytes, err := os.ReadFile(output)
	if err != nil {
		t.Fatal(err)
	}
	if bytes.Contains(outBytes, []byte("HIDDENSECRET")) {
		t.Fatal("output bytes still contain the hidden secret")
	}
	texts := redactFixtureText(t, output)
	if strings.Contains(texts[0], "HIDDENSECRET") || !strings.Contains(texts[0], "KEEP VISIBLE") {
		t.Fatalf("output text = %q", texts[0])
	}
	after, _ := os.ReadFile(input)
	if !bytes.Equal(before, after) {
		t.Fatal("input changed during optional-content redaction")
	}
}

func writeType3PDF(t *testing.T, path string) {
	t.Helper()
	content := "BT /T3 12 Tf 1 0 0 1 50 700 Tm (SECRET) Tj ET"
	objects := map[int]string{
		1: "<< /Type /Catalog /Pages 2 0 R >>",
		2: "<< /Type /Pages /Kids [3 0 R] /Count 1 >>",
		3: "<< /Type /Page /Parent 2 0 R /MediaBox [0 0 612 792] /Resources << /Font << /T3 4 0 R >> >> /Contents 5 0 R >>",
		4: "<< /Type /Font /Subtype /Type3 /FontBBox [0 0 1000 1000] /FontMatrix [0.001 0 0 0.001 0 0] /CharProcs << >> /Encoding /WinAnsiEncoding /FirstChar 32 /LastChar 126 /Widths [500] >>",
		5: streamRedactObject(content),
	}
	if err := os.WriteFile(path, buildRedactManualPDF(t, objects, 1), 0o644); err != nil {
		t.Fatalf("write Type3 fixture: %v", err)
	}
}

func TestRedactPDFEncryptedUnsupportedAndInvalidTargets(t *testing.T) {
	dir := t.TempDir()

	t.Run("encrypted refused", func(t *testing.T) {
		plain := filepath.Join(dir, "plain.pdf")
		encrypted := filepath.Join(dir, "encrypted.pdf")
		writeRedactTextPDF(t, plain, "SECRET")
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
		output := filepath.Join(dir, "encrypted_redacted.pdf")
		_, redactErr := RedactPDF(context.Background(), encrypted, output, RedactOptions{Terms: "SECRET"})
		if redactErr == nil || redactErr.Code != ErrorCodeRedactEncrypted {
			t.Fatalf("error = %+v, want %s", redactErr, ErrorCodeRedactEncrypted)
		}
		if _, statErr := os.Stat(output); !os.IsNotExist(statErr) {
			t.Fatal("encrypted redaction must not publish output")
		}
	})

	t.Run("type3 unsupported", func(t *testing.T) {
		input := filepath.Join(dir, "type3.pdf")
		output := filepath.Join(dir, "type3_redacted.pdf")
		writeType3PDF(t, input)
		_, redactErr := RedactPDF(context.Background(), input, output, RedactOptions{Terms: "SECRET"})
		if redactErr == nil || redactErr.Code != ErrorCodeRedactUnsupported {
			t.Fatalf("error = %+v, want %s", redactErr, ErrorCodeRedactUnsupported)
		}
		if _, statErr := os.Stat(output); !os.IsNotExist(statErr) {
			t.Fatal("unsupported redaction must not publish output")
		}
	})

	t.Run("page out of range is typed invalid target", func(t *testing.T) {
		input := filepath.Join(dir, "onepage.pdf")
		output := filepath.Join(dir, "onepage_redacted.pdf")
		writeRedactTextPDF(t, input, "SECRET")
		_, redactErr := RedactPDF(context.Background(), input, output, RedactOptions{Terms: "SECRET", Pages: "9"})
		if redactErr == nil || redactErr.Code != ErrorCodeRedactInvalidTarget {
			t.Fatalf("error = %+v, want %s", redactErr, ErrorCodeRedactInvalidTarget)
		}
	})
}

func TestValidateRedactOptions(t *testing.T) {
	longTerm := strings.Repeat("a", RedactMaxTermRunes+1)
	longRegex := strings.Repeat("a", RedactMaxRegexRunes+1)
	tooManyTerms := strings.Repeat("x\n", RedactMaxTerms+1)
	tooManyRegions := strings.Repeat("1,0,0,1,1\n", RedactMaxRegions+1)
	tooManyPages := "1-" + fmt.Sprint(RedactMaxPagesFilter+1)

	tests := []struct {
		name     string
		opts     RedactOptions
		wantCode string
	}{
		{name: "no targets", opts: RedactOptions{}, wantCode: ErrorCodeRedactInvalidOptions},
		{name: "blank lines only", opts: RedactOptions{Terms: "\n \n\t\n"}, wantCode: ErrorCodeRedactInvalidOptions},
		{name: "too many terms", opts: RedactOptions{Terms: tooManyTerms}, wantCode: ErrorCodeRedactInvalidOptions},
		{name: "too many regions", opts: RedactOptions{Regions: tooManyRegions}, wantCode: ErrorCodeRedactInvalidOptions},
		{name: "term too long", opts: RedactOptions{Terms: longTerm}, wantCode: ErrorCodeRedactInvalidOptions},
		{name: "option too long", opts: RedactOptions{Terms: strings.Repeat("x", RedactMaxOptionTextRunes+1)}, wantCode: ErrorCodeRedactInvalidOptions},
		{name: "NUL in terms", opts: RedactOptions{Terms: "SEC\x00RET"}, wantCode: ErrorCodeRedactInvalidOptions},
		{name: "invalid regex", opts: RedactOptions{Terms: "(", UseRegex: true}, wantCode: ErrorCodeRedactInvalidTarget},
		{name: "empty matching regex", opts: RedactOptions{Terms: "a*", UseRegex: true}, wantCode: ErrorCodeRedactInvalidTarget},
		{name: "regex too long", opts: RedactOptions{Terms: longRegex, UseRegex: true}, wantCode: ErrorCodeRedactInvalidTarget},
		{name: "pages syntax", opts: RedactOptions{Terms: "A", Pages: "1-"}, wantCode: ErrorCodeRedactInvalidOptions},
		{name: "pages overlap", opts: RedactOptions{Terms: "A", Pages: "1-2,2"}, wantCode: ErrorCodeRedactInvalidOptions},
		{name: "pages too many", opts: RedactOptions{Terms: "A", Pages: tooManyPages}, wantCode: ErrorCodeRedactInvalidOptions},
		{name: "region fields", opts: RedactOptions{Regions: "1,10,20,30"}, wantCode: ErrorCodeRedactInvalidTarget},
		{name: "region page", opts: RedactOptions{Regions: "0,10,20,30,40"}, wantCode: ErrorCodeRedactInvalidTarget},
		{name: "region zero width", opts: RedactOptions{Regions: "1,10,20,0,5"}, wantCode: ErrorCodeRedactInvalidTarget},
		{name: "region bad number", opts: RedactOptions{Regions: "1,x,20,30,40"}, wantCode: ErrorCodeRedactInvalidTarget},
		{
			name:     "expanded target limit",
			opts:     RedactOptions{Terms: strings.Repeat("x\n", RedactMaxTerms), Pages: "1-21"},
			wantCode: ErrorCodeRedactLimit,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := ValidateRedactOptions(tt.opts)
			if err == nil || err.Code != tt.wantCode {
				t.Fatalf("error = %+v, want code %s", err, tt.wantCode)
			}
		})
	}

	valid := []RedactOptions{
		{Terms: "SECRET"},
		{Terms: "SECRET\n\n  KEEP  \n"},
		{Terms: `SECRET-\d+`, UseRegex: true},
		{Regions: "1,10,20,30,40"},
		{Terms: "SECRET", Regions: "2,10,20,30,40", Pages: "1-3,5"},
	}
	for index, opts := range valid {
		if err := ValidateRedactOptions(opts); err != nil {
			t.Fatalf("valid case %d rejected: %+v", index, err)
		}
	}
}

func TestParseRedactOptionsExpandsTargets(t *testing.T) {
	parsed, err := parseRedactOptions(RedactOptions{
		Terms:   "SECRET\n\n  KEEP \n",
		Regions: "2,10,20,30,40",
		Pages:   "1-3,5",
	})
	if err != nil {
		t.Fatalf("parse: %+v", err)
	}
	if len(parsed.terms) != 2 || parsed.terms[0] != "SECRET" || parsed.terms[1] != "KEEP" {
		t.Fatalf("terms = %#v", parsed.terms)
	}
	if fmt.Sprint(parsed.pageFilter) != "[1 2 3 5]" {
		t.Fatalf("page filter = %v", parsed.pageFilter)
	}
	targets := parsed.libraryTargets()
	if len(targets) != 2*4+1 {
		t.Fatalf("targets = %d (%#v)", len(targets), targets)
	}
	for _, target := range targets[:4] {
		if target.Term != "SECRET" {
			t.Fatalf("unexpected target order: %#v", targets)
		}
		if target.Page != 1 && target.Page != 2 && target.Page != 3 && target.Page != 5 {
			t.Fatalf("target page = %d", target.Page)
		}
	}
	if targets[4].Term != "KEEP" || targets[4].Page != 1 {
		t.Fatalf("second term target = %#v", targets[4])
	}
	regionTarget := targets[len(targets)-1]
	if regionTarget.Page != 2 || regionTarget.Rect == nil || regionTarget.Rect.X2 != 40 || regionTarget.Rect.Y2 != 60 {
		t.Fatalf("region target = %#v", regionTarget)
	}

	allPages, allErr := parseRedactOptions(RedactOptions{Terms: "SECRET"})
	if allErr != nil {
		t.Fatalf("all pages parse: %+v", allErr)
	}
	allTargets := allPages.libraryTargets()
	if len(allTargets) != 1 || allTargets[0].Page != 0 {
		t.Fatalf("all-pages targets = %#v", allTargets)
	}
}

func TestRedactPDFSecondaryTextCheck(t *testing.T) {
	originalLookPath := redactLookPath
	originalRunner := redactRunTextCheck
	t.Cleanup(func() {
		redactLookPath = originalLookPath
		redactRunTextCheck = originalRunner
	})

	dir := t.TempDir()
	input := filepath.Join(dir, "secondary.pdf")
	writeRedactTextPDF(t, input, "Public SECRET value", "KEEP page two", "SECRET page three")

	t.Run("missing binary is skipped", func(t *testing.T) {
		redactLookPath = func(string) (string, error) { return "", errors.New("not found") }
		output := filepath.Join(dir, "skipped_redacted.pdf")
		outcome, redactErr := RedactPDF(context.Background(), input, output, RedactOptions{Terms: "SECRET", Pages: "1"})
		if redactErr != nil {
			t.Fatalf("RedactPDF: %v", redactErr)
		}
		if outcome.SecondaryTextCheck != "skipped" {
			t.Fatalf("secondary check = %q", outcome.SecondaryTextCheck)
		}
	})

	t.Run("clean output passes", func(t *testing.T) {
		redactLookPath = func(string) (string, error) { return "/usr/bin/pdftotext", nil }
		redactRunTextCheck = func(context.Context, string, string) (string, bool, int, error) {
			return "Public  value\n\fKEEP page two\n\fSECRET page three\n\f", false, 0, nil
		}
		output := filepath.Join(dir, "clean_redacted.pdf")
		outcome, redactErr := RedactPDF(context.Background(), input, output, RedactOptions{Terms: "SECRET", Pages: "1"})
		if redactErr != nil {
			t.Fatalf("RedactPDF: %v", redactErr)
		}
		if outcome.SecondaryTextCheck != "passed" {
			t.Fatalf("secondary check = %q", outcome.SecondaryTextCheck)
		}
	})

	t.Run("leak in target scope fails closed", func(t *testing.T) {
		redactLookPath = func(string) (string, error) { return "/usr/bin/pdftotext", nil }
		redactRunTextCheck = func(context.Context, string, string) (string, bool, int, error) {
			return "Public SECRET value\n\fKEEP page two\n\fSECRET page three\n\f", false, 0, nil
		}
		output := filepath.Join(dir, "leak_redacted.pdf")
		_, redactErr := RedactPDF(context.Background(), input, output, RedactOptions{Terms: "SECRET", Pages: "1"})
		if redactErr == nil || redactErr.Code != ErrorCodeRedactVerifyFailed {
			t.Fatalf("error = %+v, want %s", redactErr, ErrorCodeRedactVerifyFailed)
		}
		if _, statErr := os.Stat(output); !os.IsNotExist(statErr) {
			t.Fatal("leaked output must not be published")
		}
		if strings.Contains(redactErr.Error(), "SECRET") {
			t.Fatalf("error leaked the redaction term: %s", redactErr.Error())
		}
	})

	t.Run("leak outside target scope is ignored", func(t *testing.T) {
		redactLookPath = func(string) (string, error) { return "/usr/bin/pdftotext", nil }
		redactRunTextCheck = func(context.Context, string, string) (string, bool, int, error) {
			return "Public  value\n\fKEEP page two\n\fSECRET page three\n\f", false, 0, nil
		}
		output := filepath.Join(dir, "scope_redacted.pdf")
		outcome, redactErr := RedactPDF(context.Background(), input, output, RedactOptions{Terms: "SECRET", Pages: "1"})
		if redactErr != nil {
			t.Fatalf("RedactPDF: %v", redactErr)
		}
		if outcome.SecondaryTextCheck != "passed" {
			t.Fatalf("secondary check = %q", outcome.SecondaryTextCheck)
		}
	})

	t.Run("runner failure warns but succeeds", func(t *testing.T) {
		redactLookPath = func(string) (string, error) { return "/usr/bin/pdftotext", nil }
		redactRunTextCheck = func(context.Context, string, string) (string, bool, int, error) {
			return "", false, 1, errors.New("pdftotext crashed")
		}
		output := filepath.Join(dir, "warn_redacted.pdf")
		outcome, redactErr := RedactPDF(context.Background(), input, output, RedactOptions{Terms: "SECRET", Pages: "1"})
		if redactErr != nil {
			t.Fatalf("RedactPDF: %v", redactErr)
		}
		if outcome.SecondaryTextCheck != "warning" {
			t.Fatalf("secondary check = %q", outcome.SecondaryTextCheck)
		}
		found := false
		for _, warning := range outcome.Warnings {
			if strings.Contains(warning, "Secondary pdftotext check could not run") {
				found = true
			}
		}
		if !found {
			t.Fatalf("warnings = %v", outcome.Warnings)
		}
	})
}

func TestPreviewRedactFileBoundsAndErrors(t *testing.T) {
	dir := t.TempDir()
	input := filepath.Join(dir, "preview.pdf")
	writeRedactTextPDF(t, input, strings.Repeat("SECRET ", 250))
	before, err := os.ReadFile(input)
	if err != nil {
		t.Fatal(err)
	}

	outcome, previewErr := PreviewRedactFile(input, RedactOptions{Terms: "SECRET"})
	if previewErr != nil {
		t.Fatalf("PreviewRedactFile: %v", previewErr)
	}
	if outcome.PageCount != 1 || outcome.TargetCount != 1 || outcome.MatchCount != 250 {
		t.Fatalf("outcome = %+v", outcome)
	}
	if !outcome.Truncated || len(outcome.Matches) != RedactPreviewMaxMatches {
		t.Fatalf("bounded matches = %d truncated=%v", len(outcome.Matches), outcome.Truncated)
	}
	after, _ := os.ReadFile(input)
	if !bytes.Equal(before, after) {
		t.Fatal("preview modified the input")
	}
	if _, statErr := os.Stat(filepath.Join(dir, "preview_redacted.pdf")); !os.IsNotExist(statErr) {
		t.Fatal("preview created an output")
	}

	missing := filepath.Join(dir, "missing.pdf")
	_, missingErr := PreviewRedactFile(missing, RedactOptions{Terms: "SECRET"})
	if missingErr == nil || missingErr.Code != ErrorCodeInvalidInputPDF {
		t.Fatalf("missing error = %+v", missingErr)
	}
	_, invalidErr := PreviewRedactFile(input, RedactOptions{})
	if invalidErr == nil || invalidErr.Code != ErrorCodeRedactInvalidOptions {
		t.Fatalf("invalid options error = %+v", invalidErr)
	}
}
