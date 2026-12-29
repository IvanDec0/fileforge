package metadata

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"fileforge-desktop/internal/models"
	"fileforge-desktop/internal/testutil"

	docx "github.com/IvanDec0/go-docx/docx"
	"github.com/IvanDec0/go-vips/vips"
)

func writeMetadataTestFile(t *testing.T, path string, data []byte) {
	t.Helper()
	if err := os.WriteFile(path, data, 0o644); err != nil {
		t.Fatalf("write fixture %s: %v", filepath.Base(path), err)
	}
}

func fileDigest(t *testing.T, path string) string {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read %s: %v", path, err)
	}
	sum := sha256.Sum256(data)
	return hex.EncodeToString(sum[:])
}

func scrubRequest(inputs []string, mode string, options map[string]any) models.JobRequest {
	return models.JobRequest{
		ToolID:     ToolIDMetadataScrub,
		Mode:       mode,
		InputPaths: inputs,
		Options:    options,
	}
}

func TestScrubToolManifest(t *testing.T) {
	manifest := NewScrubTool().Manifest()
	if manifest.ToolID != ToolIDMetadataScrub || manifest.Domain != "metadata" {
		t.Fatalf("manifest = %+v", manifest)
	}
	if !manifest.SupportsSingle || !manifest.SupportsBatch {
		t.Fatal("expected single and batch support")
	}
	wantExts := []string{"jpg", "jpeg", "png", "webp", "pdf", "docx"}
	if len(manifest.InputExtensions) != len(wantExts) || len(manifest.OutputExtensions) != len(wantExts) {
		t.Fatalf("extensions = %v / %v", manifest.InputExtensions, manifest.OutputExtensions)
	}
	for i := range wantExts {
		if manifest.InputExtensions[i] != wantExts[i] || manifest.OutputExtensions[i] != wantExts[i] {
			t.Fatalf("extensions = %v / %v, want %v", manifest.InputExtensions, manifest.OutputExtensions, wantExts)
		}
	}
	if len(manifest.RuntimeDeps) != 0 {
		t.Fatalf("runtime deps = %v, want none", manifest.RuntimeDeps)
	}
}

func TestScrubToolPlanComputesCollisionSafeOutputsWithoutWriting(t *testing.T) {
	dir := t.TempDir()
	jpg := filepath.Join(dir, "photo.jpg")
	pdf := filepath.Join(dir, "doc.pdf")
	tiff := filepath.Join(dir, "scan.tiff")
	writeMetadataTestFile(t, jpg, buildJPEGMetadataFixture(t))
	writeMetadataTestFile(t, pdf, buildRichPDFFixture(t))
	writeMetadataTestFile(t, tiff, buildTIFFInspectorFixture(t))
	existing := filepath.Join(dir, "photo_clean.jpg")
	writeMetadataTestFile(t, existing, []byte("taken"))

	tool := NewScrubTool()
	plan, planErr := tool.Plan(context.Background(), scrubRequest([]string{jpg, pdf, tiff}, "batch", nil))
	if planErr != nil {
		t.Fatalf("plan: %+v", planErr)
	}
	if !plan.Success || len(plan.Outputs) != 3 {
		t.Fatalf("plan = %+v", plan)
	}
	if plan.Outputs[0].OutputPath != filepath.Join(dir, "photo_clean-2.jpg") || !plan.Outputs[0].Adjusted {
		t.Fatalf("collision output = %+v", plan.Outputs[0])
	}
	if plan.Outputs[1].OutputPath != filepath.Join(dir, "doc_clean.pdf") {
		t.Fatalf("pdf output = %q", plan.Outputs[1].OutputPath)
	}
	if plan.Outputs[2].OutputPath != filepath.Join(dir, "scan_clean.tiff") {
		t.Fatalf("tiff output = %q", plan.Outputs[2].OutputPath)
	}
	joinedWarnings := strings.Join(plan.Warnings, "\n")
	wantWarnings := []string{"already exists", "cannot process", "Encrypted PDFs are refused"}
	for _, want := range wantWarnings {
		if !strings.Contains(joinedWarnings, want) {
			t.Errorf("plan warnings = %q, want %q", joinedWarnings, want)
		}
	}
	for _, output := range plan.Outputs {
		if _, statErr := os.Stat(output.OutputPath); !os.IsNotExist(statErr) {
			t.Fatalf("plan must not create %s (stat err %v)", output.OutputPath, statErr)
		}
	}
	testutil.AssertPlannedOutputsDoNotCollideWithInputs(t, plan, []string{jpg, pdf, tiff})
	for _, key := range scrubBoolOptionKeys {
		if value, ok := plan.EffectiveOptions[key]; !ok || value != false {
			t.Errorf("effective option %s = %v (present=%v), want false", key, value, ok)
		}
	}
}

func TestScrubToolPlanHonorsOutputDirAndValidatesOptions(t *testing.T) {
	dir := t.TempDir()
	input := filepath.Join(dir, "photo.jpg")
	writeMetadataTestFile(t, input, buildJPEGMetadataFixture(t))
	outDir := filepath.Join(dir, "out")
	if err := os.Mkdir(outDir, 0o755); err != nil {
		t.Fatal(err)
	}
	tool := NewScrubTool()
	req := scrubRequest([]string{input}, "single", map[string]any{
		"keepComments": "true",
		"stripICC":     true,
	})
	req.OutputDir = outDir
	plan, planErr := tool.Plan(context.Background(), req)
	if planErr != nil {
		t.Fatalf("plan: %+v", planErr)
	}
	if plan.Outputs[0].OutputPath != filepath.Join(outDir, "photo_clean.jpg") {
		t.Fatalf("output = %q", plan.Outputs[0].OutputPath)
	}
	if plan.EffectiveOptions["keepComments"] != true || plan.EffectiveOptions["stripICC"] != true {
		t.Fatalf("effective options = %+v", plan.EffectiveOptions)
	}

	tests := []struct {
		name string
		req  models.JobRequest
		want string
	}{
		{
			name: "unknown option",
			req:  scrubRequest([]string{input}, "single", map[string]any{"password": "secret"}),
			want: ErrorCodeOptionInvalid,
		},
		{
			name: "invalid bool",
			req:  scrubRequest([]string{input}, "single", map[string]any{"stripICC": "maybe"}),
			want: ErrorCodeOptionInvalid,
		},
		{
			name: "outputPath rejected",
			req:  scrubRequest([]string{input}, "single", map[string]any{"outputPath": "/tmp/out.jpg"}),
			want: ErrorCodeOptionInvalid,
		},
		{
			name: "invalid mode",
			req:  scrubRequest([]string{input}, "nope", nil),
			want: ErrorCodeModeInvalid,
		},
		{
			name: "single count",
			req:  scrubRequest([]string{input, input}, "single", nil),
			want: ErrorCodeInputRequired,
		},
		{
			name: "empty input",
			req:  scrubRequest([]string{" "}, "single", nil),
			want: ErrorCodeInputRequired,
		},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			_, planErr := tool.Plan(context.Background(), tc.req)
			if planErr == nil || planErr.DetailCode != tc.want {
				t.Fatalf("plan error = %+v, want detail %s", planErr, tc.want)
			}
		})
	}

	badDir := scrubRequest([]string{input}, "single", nil)
	badDir.OutputDir = filepath.Join(dir, "missing")
	_, dirErr := tool.Plan(context.Background(), badDir)
	if dirErr == nil || dirErr.DetailCode != ErrorCodeOutputDirInvalid {
		t.Fatalf("missing output dir error = %+v", dirErr)
	}

	many := make([]string, scrubMaxInputs+1)
	for i := range many {
		many[i] = input
	}
	_, limitErr := tool.Plan(context.Background(), scrubRequest(many, "batch", nil))
	if limitErr == nil || limitErr.DetailCode != ErrorCodeInputLimit {
		t.Fatalf("input limit error = %+v", limitErr)
	}
}

func TestScrubToolExecuteSingleImage(t *testing.T) {
	dir := t.TempDir()
	input := filepath.Join(dir, "photo.jpg")
	writeMetadataTestFile(t, input, buildJPEGMetadataFixture(t))
	before := fileDigest(t, input)

	item, execErr := NewScrubTool().ExecuteSingle(context.Background(), scrubRequest([]string{input}, "single", nil))
	if execErr != nil {
		t.Fatalf("execute: %+v", execErr)
	}
	if !item.Success || item.OutputPath != filepath.Join(dir, "photo_clean.jpg") {
		t.Fatalf("item = %+v", item)
	}
	if len(item.Outputs) != 1 || item.Outputs[0] != item.OutputPath || item.OutputCount != 1 {
		t.Fatalf("item outputs = %+v", item)
	}
	if after := fileDigest(t, input); after != before {
		t.Fatalf("input changed: %s -> %s", before, after)
	}
	output, err := os.ReadFile(item.OutputPath)
	if err != nil {
		t.Fatalf("read output: %v", err)
	}
	report, probeErr := vips.ProbeMetadata(output)
	if probeErr != nil {
		t.Fatalf("probe output: %v", probeErr)
	}
	if report.XMP.Present || report.GPS.Present || len(report.Comments) > 0 {
		t.Fatalf("output still has identifying metadata: %+v", report)
	}
	if item.Details["format"] != "image-jpeg" {
		t.Fatalf("details format = %v", item.Details["format"])
	}
	if removedCount, ok := item.Details["removedCount"].(int); !ok || removedCount == 0 {
		t.Fatalf("details removedCount = %#v", item.Details["removedCount"])
	}
	if _, ok := item.Details["before"]; !ok {
		t.Fatal("details missing before summary")
	}
	if _, ok := item.Details["after"]; !ok {
		t.Fatal("details missing after summary")
	}
	if _, ok := item.Details["removed"]; !ok {
		t.Fatal("details missing removed list")
	}
}

func TestScrubToolBatchPartialSuccess(t *testing.T) {
	dir := t.TempDir()
	goodJPG := filepath.Join(dir, "good.jpg")
	goodDOCX := filepath.Join(dir, "good.docx")
	encryptedPDF := filepath.Join(dir, "secret.pdf")
	brokenDOCX := filepath.Join(dir, "broken.docx")
	tiff := filepath.Join(dir, "scan.tiff")
	writeMetadataTestFile(t, goodJPG, buildJPEGMetadataFixture(t))
	writeMetadataTestFile(t, goodDOCX, buildRichDOCXFixture(t))
	writeMetadataTestFile(t, encryptedPDF, buildEncryptedPDFFixture(t))
	writeMetadataTestFile(t, brokenDOCX, []byte("not a zip"))
	writeMetadataTestFile(t, tiff, buildTIFFInspectorFixture(t))

	inputs := []string{goodJPG, encryptedPDF, brokenDOCX, tiff, goodDOCX}
	plan, planErr := NewScrubTool().Plan(context.Background(), scrubRequest(inputs, "batch", nil))
	if planErr != nil {
		t.Fatalf("plan: %+v", planErr)
	}
	if len(plan.Outputs) != len(inputs) {
		t.Fatalf("plan outputs = %d", len(plan.Outputs))
	}

	items, execErr := NewScrubTool().ExecuteBatch(context.Background(), scrubRequest(inputs, "batch", nil), nil)
	if execErr == nil || execErr.DetailCode != ErrorCodeScrubFailed {
		t.Fatalf("batch error = %+v, want aggregate %s", execErr, ErrorCodeScrubFailed)
	}
	if len(items) != len(inputs) {
		t.Fatalf("items = %d, want %d", len(items), len(inputs))
	}
	want := []struct {
		success bool
		code    string
	}{
		{success: true},
		{success: false, code: ErrorCodeEncrypted},
		{success: false, code: ErrorCodeInvalidInput},
		{success: false, code: ErrorCodeScrubUnsupported},
		{success: true},
	}
	for i, tc := range want {
		if items[i].InputPath != inputs[i] {
			t.Errorf("items[%d].InputPath = %q, want %q", i, items[i].InputPath, inputs[i])
		}
		if items[i].Success != tc.success {
			t.Errorf("items[%d].Success = %v, want %v (error %+v)", i, items[i].Success, tc.success, items[i].Error)
		}
		if tc.success {
			if items[i].Error != nil || items[i].OutputPath == "" {
				t.Errorf("items[%d] = %+v", i, items[i])
			}
			if _, statErr := os.Stat(items[i].OutputPath); statErr != nil {
				t.Errorf("successful item output missing: %v", statErr)
			}
			continue
		}
		if items[i].Error == nil || items[i].Error.DetailCode != tc.code {
			t.Errorf("items[%d].Error = %+v, want %s", i, items[i].Error, tc.code)
		}
		if _, statErr := os.Stat(items[i].OutputPath); !os.IsNotExist(statErr) {
			t.Errorf("failed item created output %s", items[i].OutputPath)
		}
	}

	doc, err := docx.Open(mustRead(t, items[4].OutputPath))
	if err != nil {
		t.Fatalf("open scrubbed batch DOCX: %v", err)
	}
	defer func() { _ = doc.Close() }()
	if !doc.Inspect().Clean() {
		t.Fatalf("batch DOCX output is not clean: %+v", doc.Inspect())
	}
}

func mustRead(t *testing.T, path string) []byte {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read %s: %v", path, err)
	}
	return data
}

func TestScrubToolExecutePlanUsesPlanOptions(t *testing.T) {
	dir := t.TempDir()
	input := filepath.Join(dir, "doc.docx")
	writeMetadataTestFile(t, input, buildRichDOCXFixture(t))
	tool := NewScrubTool()
	req := scrubRequest([]string{input}, "single", map[string]any{"keepComments": true})
	plan, planErr := tool.Plan(context.Background(), req)
	if planErr != nil {
		t.Fatalf("plan: %+v", planErr)
	}

	// The retried request drops the options; the plan's effective values must win.
	retryReq := scrubRequest([]string{input}, "single", nil)
	items, execErr := tool.ExecutePlan(context.Background(), retryReq, plan, nil)
	if execErr != nil {
		t.Fatalf("execute plan: %+v", execErr)
	}
	if len(items) != 1 || !items[0].Success {
		t.Fatalf("items = %+v", items)
	}
	doc, err := docx.Open(mustRead(t, items[0].OutputPath))
	if err != nil {
		t.Fatalf("open output DOCX: %v", err)
	}
	defer func() { _ = doc.Close() }()
	post := doc.Inspect()
	if post.Comments.Count == 0 {
		t.Fatalf("comments were not kept from plan options: %+v", post)
	}
	if post.CoreProperties.Title != "" || post.CustomProperties.Count != 0 {
		t.Fatalf("other categories should be removed: %+v", post)
	}
}

func TestScrubToolExecuteSingleTypedFailuresAndNoOutput(t *testing.T) {
	dir := t.TempDir()
	encrypted := filepath.Join(dir, "secret.pdf")
	writeMetadataTestFile(t, encrypted, buildEncryptedPDFFixture(t))
	unsupported := filepath.Join(dir, "notes.txt")
	writeMetadataTestFile(t, unsupported, []byte("hello"))
	broken := filepath.Join(dir, "broken.docx")
	writeMetadataTestFile(t, broken, []byte("not a zip"))

	tests := []struct {
		name     string
		input    string
		wantCode string
		output   string
	}{
		{name: "encrypted PDF", input: encrypted, wantCode: ErrorCodeEncrypted, output: filepath.Join(dir, "secret_clean.pdf")},
		{name: "unsupported format", input: unsupported, wantCode: ErrorCodeUnsupportedFormat, output: filepath.Join(dir, "notes_clean.txt")},
		{name: "malformed DOCX", input: broken, wantCode: ErrorCodeInvalidInput, output: filepath.Join(dir, "broken_clean.docx")},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			item, execErr := NewScrubTool().ExecuteSingle(context.Background(), scrubRequest([]string{tc.input}, "single", nil))
			if execErr == nil || execErr.DetailCode != tc.wantCode {
				t.Fatalf("error = %+v, want %s", execErr, tc.wantCode)
			}
			if item.Success || item.Error == nil || item.Error.DetailCode != tc.wantCode {
				t.Fatalf("item = %+v", item)
			}
			if _, statErr := os.Stat(tc.output); !os.IsNotExist(statErr) {
				t.Fatalf("failure created output %s", tc.output)
			}
		})
	}
}

func TestScrubToolExecutePlanNeverOverwritesExistingOutput(t *testing.T) {
	dir := t.TempDir()
	input := filepath.Join(dir, "photo.png")
	writeMetadataTestFile(t, input, buildPNGMetadataFixture(t))
	tool := NewScrubTool()
	plan, planErr := tool.Plan(context.Background(), scrubRequest([]string{input}, "single", nil))
	if planErr != nil {
		t.Fatalf("plan: %+v", planErr)
	}
	outputPath := plan.Outputs[0].OutputPath
	writeMetadataTestFile(t, outputPath, []byte("existing output"))
	before := fileDigest(t, outputPath)

	items, execErr := tool.ExecutePlan(context.Background(), scrubRequest([]string{input}, "single", nil), plan, nil)
	if execErr == nil || execErr.DetailCode != ErrorCodeScrubFailed {
		t.Fatalf("execute plan error = %+v", execErr)
	}
	if len(items) != 1 || items[0].Success || items[0].Error == nil || items[0].Error.DetailCode != ErrorCodeOutputExists {
		t.Fatalf("items = %+v", items)
	}
	if after := fileDigest(t, outputPath); after != before {
		t.Fatal("existing output was overwritten")
	}
}

func TestScrubToolExecutePlanCancellation(t *testing.T) {
	dir := t.TempDir()
	input := filepath.Join(dir, "photo.jpg")
	writeMetadataTestFile(t, input, buildJPEGMetadataFixture(t))
	tool := NewScrubTool()
	plan, planErr := tool.Plan(context.Background(), scrubRequest([]string{input}, "single", nil))
	if planErr != nil {
		t.Fatalf("plan: %+v", planErr)
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	items, execErr := tool.ExecutePlan(ctx, scrubRequest([]string{input}, "single", nil), plan, nil)
	if execErr == nil || execErr.Code != "CANCELED" {
		t.Fatalf("cancel error = %+v", execErr)
	}
	if len(items) != 0 {
		t.Fatalf("canceled items = %+v", items)
	}
	if _, statErr := os.Stat(plan.Outputs[0].OutputPath); !os.IsNotExist(statErr) {
		t.Fatal("canceled execution created an output")
	}
}
