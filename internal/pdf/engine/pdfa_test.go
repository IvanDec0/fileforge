package engine

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

func TestPDFAProfileValidationAndArgs(t *testing.T) {
	tests := []struct {
		profile     string
		wantProfile string
		wantPart    string
		wantCompat  string
	}{
		{profile: "", wantProfile: PDFAProfile2B, wantPart: "-dPDFA=2", wantCompat: "-dCompatibilityLevel=1.7"},
		{profile: "pdfa-1b", wantProfile: PDFAProfile1B, wantPart: "-dPDFA=1", wantCompat: "-dCompatibilityLevel=1.4"},
		{profile: "pdfa-2b", wantProfile: PDFAProfile2B, wantPart: "-dPDFA=2", wantCompat: "-dCompatibilityLevel=1.7"},
		{profile: "pdfa-3b", wantProfile: PDFAProfile3B, wantPart: "-dPDFA=3", wantCompat: "-dCompatibilityLevel=1.7"},
	}

	for _, tc := range tests {
		t.Run(tc.profile, func(t *testing.T) {
			normalized, err := NormalizePDFAProfile(tc.profile)
			if err != nil {
				t.Fatalf("normalize %q: %v", tc.profile, err)
			}
			if normalized != tc.wantProfile {
				t.Fatalf("normalized = %q, want %q", normalized, tc.wantProfile)
			}
			spec, specErr := resolvePDFAProfileSpec(tc.profile)
			if specErr != nil {
				t.Fatalf("spec: %v", specErr)
			}
			args := pdfaGhostscriptArgs(spec, "input.pdf", "output.pdf", "def.ps")
			joined := strings.Join(args, "\n")
			for _, want := range []string{
				"-dBATCH",
				"-dNOPAUSE",
				"-dSAFER",
				"-sDEVICE=pdfwrite",
				tc.wantCompat,
				tc.wantPart,
				"-dPDFACompatibilityPolicy=1",
				"-sColorConversionStrategy=RGB",
				"-sProcessColorModel=DeviceRGB",
				"-dNONATIVEFONTMAP",
				"-dSubsetFonts=false",
				"-sOutputFile=output.pdf",
				"def.ps",
				"input.pdf",
			} {
				if !strings.Contains(joined, want) {
					t.Fatalf("args missing %q: %v", want, args)
				}
			}
			if args[len(args)-1] != "input.pdf" || args[len(args)-2] != "def.ps" {
				t.Fatalf("definition and input must be the final two arguments, got %v", args)
			}
		})
	}

	_, invalid := NormalizePDFAProfile("pdfa-4")
	if invalid == nil || invalid.Code != ErrorCodePDFAProfileInvalid {
		t.Fatalf("invalid profile error = %+v, want %s", invalid, ErrorCodePDFAProfileInvalid)
	}
	profiles, ok := invalid.Details["profiles"].([]string)
	if !ok || len(profiles) != 3 {
		t.Fatalf("profile list details = %#v", invalid.Details["profiles"])
	}
}

func TestPDFADefinitionScriptEmbedsOutputIntent(t *testing.T) {
	script := pdfaDefinitionScript()
	for _, want := range []string{
		"/_objdef {icc_PDFA} /type /stream /OBJ pdfmark",
		"/N 3",
		"/S /GTS_PDFA1",
		"/DestOutputProfile {icc_PDFA}",
		"/OutputConditionIdentifier (sRGB)",
		"/OutputIntents [ {OutputIntent_PDFA} ]",
	} {
		if !strings.Contains(script, want) {
			t.Fatalf("definition script missing %q", want)
		}
	}
	if strings.Contains(script, "(r) file") || strings.Contains(script, "PDFA_def.ps") {
		t.Fatal("definition script must not read external files")
	}
	if len(pdfaICCProfile) == 0 || !strings.Contains(script, fmt.Sprintf("<%x", pdfaICCProfile[:4])) {
		t.Fatal("definition script must embed the ICC profile bytes")
	}
}

func TestCheckPDFAGhostscriptMissing(t *testing.T) {
	original := GhostscriptLookPath
	t.Cleanup(func() { GhostscriptLookPath = original })
	GhostscriptLookPath = func() bool { return false }

	err := CheckPDFAGhostscript()
	if err == nil || err.Code != ErrorCodePDFAGhostscriptMissing {
		t.Fatalf("error = %+v, want %s", err, ErrorCodePDFAGhostscriptMissing)
	}
	if !strings.Contains(err.Message, "Ghostscript") {
		t.Fatalf("message lacks guidance: %q", err.Message)
	}
	for _, name := range GhostscriptBinaryNames {
		if !strings.Contains(err.Message, name) {
			t.Fatalf("message = %q, want candidate %q listed", err.Message, name)
		}
	}
	if err.Details["runtime"] != "gs" {
		t.Fatalf("details = %+v", err.Details)
	}

	dir := t.TempDir()
	input := filepath.Join(dir, "doc.pdf")
	output := filepath.Join(dir, "doc_pdfa.pdf")
	writeTestPDF(t, input)
	if _, convertErr := ConvertPDFA(context.Background(), input, output, PDFAProfile2B); convertErr == nil || convertErr.Code != ErrorCodePDFAGhostscriptMissing {
		t.Fatalf("ConvertPDFA error = %+v, want %s", convertErr, ErrorCodePDFAGhostscriptMissing)
	}
	if _, statErr := os.Stat(output); !errors.Is(statErr, os.ErrNotExist) {
		t.Fatalf("missing gs must not create output, stat = %v", statErr)
	}
}

func TestRunPDFAGhostscriptFakeRunnerCapturesArgs(t *testing.T) {
	dir := t.TempDir()
	input := filepath.Join(dir, "input.pdf")
	output := filepath.Join(dir, "output.pdf")
	writeTestPDF(t, input)

	var gotBinary string
	var gotArgs []string
	definitionPath := ""
	runErr := RunPDFAGhostscript(context.Background(), input, output, PDFAOptions{
		Profile:    PDFAProfile1B,
		BinaryPath: "/fake/gswin64c",
		Runner: func(_ context.Context, binaryPath string, args []string) (string, error) {
			gotBinary = binaryPath
			gotArgs = append([]string(nil), args...)
			if len(args) >= 2 {
				definitionPath = args[len(args)-2]
			}
			return "", os.WriteFile(output, []byte("%PDF-1.4\nfake"), 0o644)
		},
	})
	if runErr != nil {
		t.Fatalf("run: %v", runErr)
	}
	if gotBinary != "/fake/gswin64c" {
		t.Fatalf("binary = %q", gotBinary)
	}
	joined := strings.Join(gotArgs, "\n")
	for _, want := range []string{"-dPDFA=1", "-dCompatibilityLevel=1.4", "-sDEVICE=pdfwrite", "-dPDFACompatibilityPolicy=1"} {
		if !strings.Contains(joined, want) {
			t.Fatalf("args missing %q: %v", want, gotArgs)
		}
	}
	if definitionPath == "" {
		t.Fatalf("definition path not found in args: %v", gotArgs)
	}
	if _, statErr := os.Stat(definitionPath); !errors.Is(statErr, os.ErrNotExist) {
		t.Fatalf("temporary definition file must be cleaned up, stat = %v", statErr)
	}
}

func TestRunPDFAGhostscriptFakeRunnerErrors(t *testing.T) {
	dir := t.TempDir()
	input := filepath.Join(dir, "input.pdf")
	output := filepath.Join(dir, "output.pdf")
	writeTestPDF(t, input)

	t.Run("failure carries stderr", func(t *testing.T) {
		err := RunPDFAGhostscript(context.Background(), input, output, PDFAOptions{
			Profile:    PDFAProfile2B,
			BinaryPath: "/fake/gs",
			Runner: func(context.Context, string, []string) (string, error) {
				return "gs exploded", errors.New("exit status 1")
			},
		})
		if err == nil || err.Code != ErrorCodePDFAFailed {
			t.Fatalf("error = %+v, want %s", err, ErrorCodePDFAFailed)
		}
		if err.Details["stderr"] != "gs exploded" {
			t.Fatalf("details = %+v", err.Details)
		}
	})

	t.Run("not found is a missing dependency", func(t *testing.T) {
		err := RunPDFAGhostscript(context.Background(), input, output, PDFAOptions{
			Profile:    PDFAProfile2B,
			BinaryPath: "gs",
			Runner: func(context.Context, string, []string) (string, error) {
				return "", &exec.Error{Name: "gs", Err: exec.ErrNotFound}
			},
		})
		if err == nil || err.Code != ErrorCodePDFAGhostscriptMissing {
			t.Fatalf("error = %+v, want %s", err, ErrorCodePDFAGhostscriptMissing)
		}
	})

	t.Run("empty output fails", func(t *testing.T) {
		err := RunPDFAGhostscript(context.Background(), input, output, PDFAOptions{
			Profile:    PDFAProfile2B,
			BinaryPath: "/fake/gs",
			Runner: func(context.Context, string, []string) (string, error) {
				return "", nil
			},
		})
		if err == nil || err.Code != ErrorCodePDFAFailed {
			t.Fatalf("error = %+v, want %s", err, ErrorCodePDFAFailed)
		}
		if _, statErr := os.Stat(output); !errors.Is(statErr, os.ErrNotExist) {
			t.Fatalf("expected no output for empty run, stat = %v", statErr)
		}
	})

	t.Run("missing resolver is a typed dependency error", func(t *testing.T) {
		if runtime.GOOS == "windows" {
			t.Skip("PATH isolation differs on Windows")
		}
		t.Setenv("PATH", t.TempDir())
		err := RunPDFAGhostscript(context.Background(), input, output, PDFAOptions{Profile: PDFAProfile2B})
		if err == nil || err.Code != ErrorCodePDFAGhostscriptMissing {
			t.Fatalf("error = %+v, want %s", err, ErrorCodePDFAGhostscriptMissing)
		}
	})
}

func minimalPDFA2BBytes() []byte {
	xmp := `<?xpacket begin="" id="W5M0MpCehiHzreSzNTczkc9d"?>` +
		`<x:xmpmeta xmlns:x="adobe:ns:meta/"><rdf:RDF xmlns:rdf="http://www.w3.org/1999/02/22-rdf-syntax-ns#">` +
		`<rdf:Description rdf:about="" xmlns:pdfaid="http://www.aiim.org/pdfa/ns/id/">` +
		`<pdfaid:part>2</pdfaid:part><pdfaid:conformance>B</pdfaid:conformance>` +
		`</rdf:Description></rdf:RDF></x:xmpmeta><?xpacket end="w"?>`
	icc := "fake-icc-profile"

	var builder strings.Builder
	builder.WriteString("%PDF-1.7\n")
	offsets := make([]int, 8)
	addObject := func(index int, body string) {
		offsets[index] = builder.Len()
		fmt.Fprintf(&builder, "%d 0 obj\n%s\nendobj\n", index, body)
	}
	addObject(1, "<< /Type /Catalog /Pages 2 0 R /Metadata 5 0 R /OutputIntents [6 0 R] >>")
	addObject(2, "<< /Type /Pages /Kids [3 0 R] /Count 1 >>")
	addObject(3, "<< /Type /Page /Parent 2 0 R /MediaBox [0 0 612 792] /Resources << >> /Contents 4 0 R >>")
	addObject(4, "<< /Length 0 >>\nstream\n\nendstream")
	addObject(5, fmt.Sprintf("<< /Type /Metadata /Subtype /XML /Length %d >>\nstream\n%s\nendstream", len(xmp), xmp))
	addObject(6, "<< /Type /OutputIntent /S /GTS_PDFA1 /OutputConditionIdentifier (sRGB) /DestOutputProfile 7 0 R >>")
	addObject(7, fmt.Sprintf("<< /N 3 /Length %d >>\nstream\n%s\nendstream", len(icc), icc))

	xrefOffset := builder.Len()
	builder.WriteString("xref\n0 8\n0000000000 65535 f \n")
	for index := 1; index < 8; index++ {
		fmt.Fprintf(&builder, "%010d 00000 n \n", offsets[index])
	}
	fmt.Fprintf(&builder, "trailer\n<< /Size 8 /Root 1 0 R >>\nstartxref\n%d\n%%%%EOF\n", xrefOffset)
	return []byte(builder.String())
}

func TestConvertPDFAPostValidationFailureDoesNotPublish(t *testing.T) {
	originalRunner := PDFAGhostscriptRunner
	originalLookPath := GhostscriptLookPath
	t.Cleanup(func() {
		PDFAGhostscriptRunner = originalRunner
		GhostscriptLookPath = originalLookPath
	})
	GhostscriptLookPath = func() bool { return true }

	dir := t.TempDir()
	input := filepath.Join(dir, "plain.pdf")
	output := filepath.Join(dir, "plain_pdfa.pdf")
	writeTestPDF(t, input)
	before := sha256File(t, input)

	PDFAGhostscriptRunner = func(_ context.Context, _, outputPath, _ string) *PageOpError {
		content, readErr := os.ReadFile(input)
		if readErr != nil {
			t.Fatalf("read input: %v", readErr)
		}
		return pageOpWriteErr(outputPath, content)
	}

	_, err := ConvertPDFA(context.Background(), input, output, PDFAProfile2B)
	if err == nil || err.Code != ErrorCodePDFAVerifyFailed {
		t.Fatalf("error = %+v, want %s", err, ErrorCodePDFAVerifyFailed)
	}
	if err.Details["ready"] != false {
		t.Fatalf("details = %+v, want ready=false", err.Details)
	}
	if _, statErr := os.Stat(output); !errors.Is(statErr, os.ErrNotExist) {
		t.Fatalf("non-conformant output must not be published, stat = %v", statErr)
	}
	if after := sha256File(t, input); after != before {
		t.Fatalf("input changed: %s -> %s", before, after)
	}
	entries, readErr := os.ReadDir(dir)
	if readErr != nil {
		t.Fatalf("read dir: %v", readErr)
	}
	for _, entry := range entries {
		if strings.HasPrefix(entry.Name(), ".fileforge-pdfa-") {
			t.Fatalf("temporary file left behind: %s", entry.Name())
		}
	}
}

func pageOpWriteErr(path string, content []byte) *PageOpError {
	if err := os.WriteFile(path, content, 0o644); err != nil {
		return &PageOpError{Code: ErrorCodePDFAFailed, Message: "write failed", Cause: err}
	}
	return nil
}

func TestConvertPDFAFakeRunnerSuccessPublishesValidatedOutput(t *testing.T) {
	originalRunner := PDFAGhostscriptRunner
	originalLookPath := GhostscriptLookPath
	t.Cleanup(func() {
		PDFAGhostscriptRunner = originalRunner
		GhostscriptLookPath = originalLookPath
	})
	GhostscriptLookPath = func() bool { return true }
	if runtime.GOOS != "windows" {
		t.Setenv("PATH", t.TempDir())
	}

	dir := t.TempDir()
	input := filepath.Join(dir, "doc.pdf")
	output := filepath.Join(dir, "doc_pdfa.pdf")
	writeTestPDF(t, input)
	before := sha256File(t, input)

	fixture := minimalPDFA2BBytes()
	PDFAGhostscriptRunner = func(_ context.Context, _, outputPath, profile string) *PageOpError {
		if profile != PDFAProfile2B {
			t.Fatalf("profile = %q, want %s", profile, PDFAProfile2B)
		}
		return pageOpWriteErr(outputPath, fixture)
	}

	outcome, err := ConvertPDFA(context.Background(), input, output, PDFAProfile2B)
	if err != nil {
		t.Fatalf("ConvertPDFA: %v", err)
	}
	if !outcome.Ready || outcome.Authoritative || outcome.Profile != PDFAProfile2B {
		t.Fatalf("outcome = %+v", outcome)
	}
	if outcome.PageCount != 1 || outcome.Report.Summary.Fail != 0 {
		t.Fatalf("outcome validation = %+v", outcome)
	}
	foundMissingVeraPDF := false
	for _, warning := range outcome.Warnings {
		if strings.Contains(warning, "veraPDF is not installed") {
			foundMissingVeraPDF = true
		}
	}
	if !foundMissingVeraPDF {
		t.Fatalf("warnings = %v, want the no-veraPDF notice", outcome.Warnings)
	}
	if after := sha256File(t, input); after != before {
		t.Fatalf("input changed: %s -> %s", before, after)
	}
	published, readErr := os.ReadFile(output)
	if readErr != nil {
		t.Fatalf("read output: %v", readErr)
	}
	if string(published) != string(fixture) {
		t.Fatal("published bytes do not match the validated staged output")
	}
}

func TestConvertPDFARejectsExistingOutput(t *testing.T) {
	originalRunner := PDFAGhostscriptRunner
	originalLookPath := GhostscriptLookPath
	t.Cleanup(func() {
		PDFAGhostscriptRunner = originalRunner
		GhostscriptLookPath = originalLookPath
	})
	GhostscriptLookPath = func() bool { return true }
	PDFAGhostscriptRunner = func(context.Context, string, string, string) *PageOpError {
		t.Fatal("runner must not run when the output already exists")
		return nil
	}

	dir := t.TempDir()
	input := filepath.Join(dir, "doc.pdf")
	output := filepath.Join(dir, "doc_pdfa.pdf")
	writeTestPDF(t, input)
	if err := os.WriteFile(output, []byte("taken"), 0o644); err != nil {
		t.Fatalf("write existing output: %v", err)
	}

	_, err := ConvertPDFA(context.Background(), input, output, PDFAProfile2B)
	if err == nil || err.Code != ErrorCodeOutputAlreadyExists {
		t.Fatalf("error = %+v, want %s", err, ErrorCodeOutputAlreadyExists)
	}
	content, readErr := os.ReadFile(output)
	if readErr != nil || string(content) != "taken" {
		t.Fatalf("existing output changed: %q, %v", content, readErr)
	}
}

func TestConvertPDFAWithVeraPDFAuthoritative(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("the fake verapdf script is POSIX")
	}

	fixture := minimalPDFA2BBytes()

	for _, compliant := range []bool{true, false} {
		name := "compliant"
		if !compliant {
			name = "non-compliant"
		}
		t.Run(name, func(t *testing.T) {
			originalRunner := PDFAGhostscriptRunner
			originalLookPath := GhostscriptLookPath
			t.Cleanup(func() {
				PDFAGhostscriptRunner = originalRunner
				GhostscriptLookPath = originalLookPath
			})
			GhostscriptLookPath = func() bool { return true }
			PDFAGhostscriptRunner = func(_ context.Context, _, outputPath, _ string) *PageOpError {
				return pageOpWriteErr(outputPath, fixture)
			}

			binDir := t.TempDir()
			script := `#!/bin/sh
cat <<'JSON'
{"report":{"jobs":[{"itemDetails":{"name":"doc.pdf"},"validationResult":[{"compliant":true,"profileName":"PDF/A-2b validation profile","statement":"PDF file is compliant","jobEndStatus":"normal","details":{"passedRules":108,"failedRules":0,"passedChecks":14462,"failedChecks":0,"ruleSummaries":[]}}]}]}}
JSON
exit 0
`
			if !compliant {
				script = `#!/bin/sh
cat <<'JSON'
{"report":{"jobs":[{"itemDetails":{"name":"doc.pdf"},"validationResult":[{"compliant":false,"profileName":"PDF/A-2b validation profile","statement":"PDF file is not compliant","jobEndStatus":"normal","details":{"passedRules":100,"failedRules":1,"passedChecks":500,"failedChecks":2,"ruleSummaries":[{"specification":"ISO 19005-2:2011","clause":"6.1.2","testNumber":1,"status":"failed","failedChecks":2,"description":"The document catalog shall contain an output intent.","checks":[{"status":"failed","location":"/Pages/Page","context":"page 1","errorMessage":"no output intent"}]}]}}]}]}}
JSON
exit 1
`
			}
			if err := os.WriteFile(filepath.Join(binDir, "verapdf"), []byte(script), 0o755); err != nil {
				t.Fatalf("write fake verapdf: %v", err)
			}
			t.Setenv("PATH", binDir+string(os.PathListSeparator)+os.Getenv("PATH"))

			dir := t.TempDir()
			input := filepath.Join(dir, "doc.pdf")
			output := filepath.Join(dir, "doc_pdfa.pdf")
			writeTestPDF(t, input)

			outcome, err := ConvertPDFA(context.Background(), input, output, PDFAProfile2B)
			if compliant {
				if err != nil {
					t.Fatalf("ConvertPDFA: %v", err)
				}
				if !outcome.Authoritative || !outcome.Ready || !outcome.Report.Authoritative {
					t.Fatalf("outcome = %+v, want authoritative compliant result", outcome)
				}
				for _, warning := range outcome.Warnings {
					if strings.Contains(warning, "veraPDF is not installed") {
						t.Fatalf("unexpected missing-veraPDF warning: %v", outcome.Warnings)
					}
				}
				if _, statErr := os.Stat(output); statErr != nil {
					t.Fatalf("output missing after compliant conversion: %v", statErr)
				}
				return
			}
			if err == nil || err.Code != ErrorCodePDFAVerifyFailed {
				t.Fatalf("error = %+v, want %s", err, ErrorCodePDFAVerifyFailed)
			}
			if err.Details["authoritative"] != true || err.Details["ready"] != false {
				t.Fatalf("details = %+v", err.Details)
			}
			failedRules, ok := err.Details["failedRules"].([]ConformanceFailedRule)
			if !ok || len(failedRules) != 1 {
				t.Fatalf("failedRules = %#v, want 1", err.Details["failedRules"])
			}
			if _, statErr := os.Stat(output); !errors.Is(statErr, os.ErrNotExist) {
				t.Fatalf("non-compliant output must not be published, stat = %v", statErr)
			}
		})
	}
}

func TestConvertPDFARealGhostscriptProfiles(t *testing.T) {
	if testing.Short() {
		t.Skip("real Ghostscript integration skipped in -short")
	}
	if _, err := exec.LookPath("gs"); err != nil {
		t.Skip("Ghostscript (gs) is not installed")
	}

	dir := t.TempDir()
	input := filepath.Join(dir, "doc.pdf")
	writeTestPDF(t, input)
	before := sha256File(t, input)

	for _, tc := range []struct {
		profile string
		header  string
	}{
		{profile: PDFAProfile1B, header: "%PDF-1.4"},
		{profile: PDFAProfile2B, header: "%PDF-1.7"},
		{profile: PDFAProfile3B, header: "%PDF-1.7"},
	} {
		t.Run(tc.profile, func(t *testing.T) {
			output := filepath.Join(dir, "out-"+tc.profile+".pdf")
			outcome, err := ConvertPDFA(context.Background(), input, output, tc.profile)
			if err != nil {
				t.Fatalf("ConvertPDFA: %v", err)
			}
			if !outcome.Ready || outcome.Report.Summary.Fail != 0 {
				t.Fatalf("outcome = %+v", outcome)
			}
			if outcome.Profile != tc.profile {
				t.Fatalf("profile = %q, want %q", outcome.Profile, tc.profile)
			}
			payload, readErr := os.ReadFile(output)
			if readErr != nil {
				t.Fatalf("read output: %v", readErr)
			}
			if !strings.HasPrefix(string(payload), tc.header) {
				t.Fatalf("header = %q, want %q", string(payload[:min(8, len(payload))]), tc.header)
			}
			report, readinessErr := AnalyzeConformance(context.Background(), output, tc.profile, ConformanceModeReadiness)
			if readinessErr != nil {
				t.Fatalf("readiness: %v", readinessErr)
			}
			if report.Summary.Fail != 0 {
				t.Fatalf("readiness report failed: %+v", report.Checks)
			}
			if check := conformanceCheck(t, report, "output-intent"); check.Status != ConformanceStatusPass {
				t.Fatalf("output intent check = %+v", check)
			}
		})
	}
	if after := sha256File(t, input); after != before {
		t.Fatalf("input changed: %s -> %s", before, after)
	}
}
