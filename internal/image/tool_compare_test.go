package image

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"image"
	"image/color"
	"image/jpeg"
	"image/png"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"fileforge-desktop/internal/models"
)

func imageCompareTestRequest(inputs []string, mode string, outputDir string, options map[string]any) models.JobRequest {
	return models.JobRequest{
		ToolID:     ToolIDImageCompare,
		Mode:       mode,
		InputPaths: inputs,
		OutputDir:  outputDir,
		Options:    options,
	}
}

func imageCompareWritePNG(t *testing.T, path string, width, height int, pixel func(x, y int) color.RGBA) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatalf("create fixture dir: %v", err)
	}
	canvas := image.NewRGBA(image.Rect(0, 0, width, height))
	for y := 0; y < height; y++ {
		for x := 0; x < width; x++ {
			canvas.SetRGBA(x, y, pixel(x, y))
		}
	}
	var buffer bytes.Buffer
	if err := png.Encode(&buffer, canvas); err != nil {
		t.Fatalf("encode PNG fixture: %v", err)
	}
	if err := os.WriteFile(path, buffer.Bytes(), 0o644); err != nil {
		t.Fatalf("write PNG fixture: %v", err)
	}
}

func imageCompareWriteJPEG(t *testing.T, path string, width, height int, fill color.RGBA) {
	t.Helper()
	canvas := image.NewRGBA(image.Rect(0, 0, width, height))
	for y := 0; y < height; y++ {
		for x := 0; x < width; x++ {
			canvas.SetRGBA(x, y, fill)
		}
	}
	var buffer bytes.Buffer
	if err := jpeg.Encode(&buffer, canvas, &jpeg.Options{Quality: 95}); err != nil {
		t.Fatalf("encode JPEG fixture: %v", err)
	}
	if err := os.WriteFile(path, buffer.Bytes(), 0o644); err != nil {
		t.Fatalf("write JPEG fixture: %v", err)
	}
}

func imageCompareSolid(r, g, b uint8) func(x, y int) color.RGBA {
	return func(x, y int) color.RGBA {
		return color.RGBA{R: r, G: g, B: b, A: 255}
	}
}

func imageCompareWhiteWithBlock(width, height int, block image.Rectangle, r, g, b uint8) func(x, y int) color.RGBA {
	return func(x, y int) color.RGBA {
		if image.Pt(x, y).In(block) {
			return color.RGBA{R: r, G: g, B: b, A: 255}
		}
		return color.RGBA{R: 255, G: 255, B: 255, A: 255}
	}
}

func imageCompareReadReport(t *testing.T, dir string) ImageCompareReport {
	t.Helper()
	payload, err := os.ReadFile(filepath.Join(dir, ImageCompareReportFile))
	if err != nil {
		t.Fatalf("read compare report: %v", err)
	}
	var report ImageCompareReport
	if err := json.Unmarshal(payload, &report); err != nil {
		t.Fatalf("decode compare report: %v", err)
	}
	return report
}

func TestImageCompareToolManifest(t *testing.T) {
	manifest := NewImageCompareTool().Manifest()

	if manifest.ToolID != ToolIDImageCompare || NewImageCompareTool().Capability() != ToolIDImageCompare {
		t.Fatalf("identity = %+v / %q", manifest, NewImageCompareTool().Capability())
	}
	if manifest.Domain != "image" {
		t.Fatalf("domain = %q, want image", manifest.Domain)
	}
	if !manifest.SupportsSingle || manifest.SupportsBatch {
		t.Fatalf("capabilities = single:%v batch:%v, want single only", manifest.SupportsSingle, manifest.SupportsBatch)
	}
	if strings.Join(manifest.InputExtensions, ",") != strings.Join(imageInputExtensions, ",") {
		t.Fatalf("input extensions = %v", manifest.InputExtensions)
	}
	if strings.Join(manifest.OutputExtensions, ",") != "json,png" {
		t.Fatalf("output extensions = %v", manifest.OutputExtensions)
	}
	if strings.Join(manifest.RuntimeDeps, ",") != "libvips" {
		t.Fatalf("runtime deps = %v", manifest.RuntimeDeps)
	}
	if manifest.MaxWorkers != 1 {
		t.Fatalf("max workers = %d, want 1", manifest.MaxWorkers)
	}
}

func TestImageCompareToolPlanResolvesDirectoryAndOptions(t *testing.T) {
	dir := t.TempDir()
	base := filepath.Join(dir, "original.png")
	revised := filepath.Join(dir, "revised.png")
	imageCompareWritePNG(t, base, 40, 30, imageCompareSolid(240, 240, 240))
	imageCompareWritePNG(t, revised, 40, 30, imageCompareSolid(240, 240, 240))

	tool := NewImageCompareTool()
	plan, planErr := tool.Plan(context.Background(), imageCompareTestRequest([]string{base, revised}, "single", "", map[string]any{
		"threshold": 12,
	}))
	if planErr != nil {
		t.Fatalf("plan: %v", planErr)
	}
	if !plan.Success || len(plan.Outputs) != 1 {
		t.Fatalf("plan = %+v", plan)
	}
	planned := plan.Outputs[0]
	if planned.OutputKind != "directory" {
		t.Fatalf("output kind = %q, want directory", planned.OutputKind)
	}
	wantPath := filepath.Join(dir, "original_compare")
	if planned.OutputPath != wantPath {
		t.Fatalf("output path = %q, want %q", planned.OutputPath, wantPath)
	}
	if planned.InputPath != base {
		t.Fatalf("planned input = %q, want base %q", planned.InputPath, base)
	}
	if planned.Adjusted || len(plan.Warnings) != 0 {
		t.Fatalf("unexpected adjusted/warnings: planned=%+v warnings=%v", planned, plan.Warnings)
	}
	if _, statErr := os.Stat(wantPath); !errors.Is(statErr, os.ErrNotExist) {
		t.Fatalf("plan must not create the output folder (stat err = %v)", statErr)
	}
	if plan.EffectiveOptions["threshold"] != 12 {
		t.Fatalf("effective options = %+v", plan.EffectiveOptions)
	}

	explicitDir := t.TempDir()
	explicitPlan, explicitErr := tool.Plan(context.Background(), imageCompareTestRequest([]string{base, revised}, "single", explicitDir, nil))
	if explicitErr != nil {
		t.Fatalf("plan explicit output dir: %v", explicitErr)
	}
	if explicitPlan.Outputs[0].OutputPath != filepath.Join(explicitDir, "original_compare") {
		t.Fatalf("explicit output = %q", explicitPlan.Outputs[0].OutputPath)
	}
	if explicitPlan.EffectiveOptions["threshold"] != ImageCompareDefaultThreshold {
		t.Fatalf("default effective threshold = %v", explicitPlan.EffectiveOptions["threshold"])
	}
}

func TestImageCompareToolPlanCollisionSafeAndSizeMismatchWarning(t *testing.T) {
	dir := t.TempDir()
	base := filepath.Join(dir, "original.png")
	revised := filepath.Join(dir, "revised.png")
	imageCompareWritePNG(t, base, 40, 30, imageCompareSolid(255, 255, 255))
	imageCompareWritePNG(t, revised, 20, 30, imageCompareSolid(255, 255, 255))

	first := filepath.Join(dir, "original_compare")
	if err := os.Mkdir(first, 0o755); err != nil {
		t.Fatalf("create first collision: %v", err)
	}
	if err := os.WriteFile(filepath.Join(first, "keep.txt"), []byte("keep"), 0o644); err != nil {
		t.Fatalf("write marker: %v", err)
	}
	second := filepath.Join(dir, "original_compare-2")
	if err := os.Mkdir(second, 0o755); err != nil {
		t.Fatalf("create second collision: %v", err)
	}

	plan, planErr := NewImageCompareTool().Plan(context.Background(), imageCompareTestRequest([]string{base, revised}, "single", "", nil))
	if planErr != nil {
		t.Fatalf("plan: %v", planErr)
	}
	want := filepath.Join(dir, "original_compare-3")
	if plan.Outputs[0].OutputPath != want {
		t.Fatalf("planned output = %q, want %q", plan.Outputs[0].OutputPath, want)
	}
	if !plan.Outputs[0].Adjusted || len(plan.Outputs[0].Warnings) == 0 {
		t.Fatalf("expected adjusted warning: %+v", plan.Outputs[0])
	}
	if !strings.Contains(strings.Join(plan.Warnings, "\n"), "sizeMismatch") {
		t.Fatalf("plan warnings = %v, want sizeMismatch notice", plan.Warnings)
	}
	if data, err := os.ReadFile(filepath.Join(first, "keep.txt")); err != nil || string(data) != "keep" {
		t.Fatalf("existing folder was modified: %q err=%v", data, err)
	}
}

func TestImageCompareToolPlanValidationErrors(t *testing.T) {
	dir := t.TempDir()
	base := filepath.Join(dir, "original.png")
	revised := filepath.Join(dir, "revised.png")
	imageCompareWritePNG(t, base, 16, 16, imageCompareSolid(255, 255, 255))
	imageCompareWritePNG(t, revised, 16, 16, imageCompareSolid(255, 255, 255))
	corrupt := filepath.Join(dir, "corrupt.png")
	if err := os.WriteFile(corrupt, []byte("not an image"), 0o644); err != nil {
		t.Fatalf("write corrupt image: %v", err)
	}
	unsupported := filepath.Join(dir, "notes.txt")
	if err := os.WriteFile(unsupported, []byte("hello"), 0o644); err != nil {
		t.Fatalf("write unsupported file: %v", err)
	}
	missing := filepath.Join(dir, "missing.png")
	notDir := filepath.Join(dir, "not-a-dir")
	if err := os.WriteFile(notDir, []byte("x"), 0o644); err != nil {
		t.Fatalf("write file: %v", err)
	}

	tool := NewImageCompareTool()
	cases := []struct {
		name     string
		request  models.JobRequest
		wantCode string
		wantSub  string
	}{
		{
			name:     "one input",
			request:  imageCompareTestRequest([]string{base}, "single", "", nil),
			wantCode: ErrorCodeImageCompareInputCount,
			wantSub:  "exactly 2",
		},
		{
			name:     "three inputs",
			request:  imageCompareTestRequest([]string{base, revised, base}, "single", "", nil),
			wantCode: ErrorCodeImageCompareInputCount,
		},
		{
			name:     "batch mode",
			request:  imageCompareTestRequest([]string{base, revised}, "batch", "", nil),
			wantCode: ErrorCodeImageCompareOptionInvalid,
		},
		{
			name:     "threshold wrong type",
			request:  imageCompareTestRequest([]string{base, revised}, "single", "", map[string]any{"threshold": "high"}),
			wantCode: ErrorCodeImageCompareThresholdInvalid,
		},
		{
			name:     "threshold fractional",
			request:  imageCompareTestRequest([]string{base, revised}, "single", "", map[string]any{"threshold": 12.5}),
			wantCode: ErrorCodeImageCompareThresholdInvalid,
		},
		{
			name:     "threshold low",
			request:  imageCompareTestRequest([]string{base, revised}, "single", "", map[string]any{"threshold": -1}),
			wantCode: ErrorCodeImageCompareThresholdInvalid,
		},
		{
			name:     "threshold high",
			request:  imageCompareTestRequest([]string{base, revised}, "single", "", map[string]any{"threshold": 256}),
			wantCode: ErrorCodeImageCompareThresholdInvalid,
		},
		{
			name:     "unknown option",
			request:  imageCompareTestRequest([]string{base, revised}, "single", "", map[string]any{"mode": "pixels"}),
			wantCode: ErrorCodeImageCompareOptionInvalid,
			wantSub:  "mode",
		},
		{
			name:     "unsupported extension",
			request:  imageCompareTestRequest([]string{base, unsupported}, "single", "", nil),
			wantCode: ErrorCodeImageCompareInputUnsupported,
		},
		{
			name:     "corrupt image",
			request:  imageCompareTestRequest([]string{base, corrupt}, "single", "", nil),
			wantCode: ErrorCodeImageCompareInputInvalid,
		},
		{
			name:     "missing image",
			request:  imageCompareTestRequest([]string{base, missing}, "single", "", nil),
			wantCode: ErrorCodeImageCompareInputInvalid,
		},
		{
			name:     "output dir not a folder",
			request:  imageCompareTestRequest([]string{base, revised}, "single", notDir, nil),
			wantCode: ErrorCodeImageCompareOutputDirInvalid,
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			_, planErr := tool.Plan(context.Background(), tc.request)
			if planErr == nil {
				t.Fatal("expected a plan error")
			}
			if planErr.DetailCode != tc.wantCode {
				t.Fatalf("detail code = %q, want %q (%+v)", planErr.DetailCode, tc.wantCode, planErr)
			}
			if tc.wantSub != "" && !strings.Contains(planErr.Message, tc.wantSub) {
				t.Fatalf("message = %q, want substring %q", planErr.Message, tc.wantSub)
			}
		})
	}
}

func TestImageCompareToolExecuteIdenticalImages(t *testing.T) {
	dir := t.TempDir()
	base := filepath.Join(dir, "original.png")
	revised := filepath.Join(dir, "revised.png")
	imageCompareWritePNG(t, base, 48, 32, imageCompareSolid(30, 120, 200))
	imageCompareWritePNG(t, revised, 48, 32, imageCompareSolid(30, 120, 200))

	item, execErr := NewImageCompareTool().ExecuteSingle(context.Background(), imageCompareTestRequest([]string{base, revised}, "single", "", nil))
	if execErr != nil {
		t.Fatalf("execute: %v", execErr)
	}
	outputDir := filepath.Join(dir, "original_compare")
	if !item.Success || item.OutputPath != outputDir || item.OutputCount != 1 {
		t.Fatalf("item = %+v", item)
	}
	if len(item.Outputs) != 1 || item.Outputs[0] != filepath.Join(outputDir, ImageCompareReportFile) {
		t.Fatalf("outputs = %v, want only report.json", item.Outputs)
	}
	if _, err := os.Stat(filepath.Join(outputDir, ImageCompareDiffFile)); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("identical images must not write diff.png, stat err = %v", err)
	}

	report := imageCompareReadReport(t, outputDir)
	if report.SchemaVersion != ImageCompareReportSchema {
		t.Fatalf("schema version = %d", report.SchemaVersion)
	}
	if report.Base != (ImageCompareInput{Name: "original.png", Width: 48, Height: 32}) {
		t.Fatalf("base = %+v", report.Base)
	}
	if report.Revised != (ImageCompareInput{Name: "revised.png", Width: 48, Height: 32}) {
		t.Fatalf("revised = %+v", report.Revised)
	}
	if report.SizeMismatch || report.DiffImage != "" || report.Threshold != ImageCompareDefaultThreshold {
		t.Fatalf("report = %+v", report)
	}
	if report.Metrics == nil {
		t.Fatal("metrics missing for identical images")
	}
	if report.Metrics.DiffPixels != 0 || report.Metrics.MAE != 0 || report.Metrics.RMSE != 0 || report.Metrics.SSIM != 1 {
		t.Fatalf("metrics = %+v", report.Metrics)
	}
	if report.Metrics.PSNR != nil {
		t.Fatalf("identical PSNR = %v, want null", *report.Metrics.PSNR)
	}
	if report.Metrics.DiffBounds != nil {
		t.Fatalf("identical diffBounds = %+v, want null", report.Metrics.DiffBounds)
	}
	if len(report.Warnings) != 0 {
		t.Fatalf("warnings = %v", report.Warnings)
	}
	if !strings.Contains(item.Message, "identical") {
		t.Fatalf("message = %q", item.Message)
	}
	if item.Details["reportPath"] != filepath.Join(outputDir, ImageCompareReportFile) || item.Details["diffImage"] != "" {
		t.Fatalf("details = %+v", item.Details)
	}

	raw, err := os.ReadFile(filepath.Join(outputDir, ImageCompareReportFile))
	if err != nil {
		t.Fatalf("read raw report: %v", err)
	}
	if bytes.Contains(raw, []byte(dir)) {
		t.Fatalf("report must not leak absolute paths: %s", raw)
	}
	if !bytes.Contains(raw, []byte(`"psnr": null`)) {
		t.Fatalf("report must encode +Inf PSNR as null: %s", raw)
	}
}

func TestImageCompareToolExecuteChangedPixelsAndDiffPNG(t *testing.T) {
	dir := t.TempDir()
	base := filepath.Join(dir, "original.png")
	revised := filepath.Join(dir, "revised.png")
	imageCompareWritePNG(t, base, 64, 48, imageCompareSolid(255, 255, 255))
	imageCompareWritePNG(t, revised, 64, 48, imageCompareWhiteWithBlock(64, 48, image.Rect(10, 12, 30, 28), 10, 20, 30))

	item, execErr := NewImageCompareTool().ExecuteSingle(context.Background(), imageCompareTestRequest([]string{base, revised}, "single", "", map[string]any{
		"threshold": 20,
	}))
	if execErr != nil {
		t.Fatalf("execute: %v", execErr)
	}
	outputDir := filepath.Join(dir, "original_compare")
	if !item.Success || item.OutputCount != 2 {
		t.Fatalf("item = %+v", item)
	}
	reportPath := filepath.Join(outputDir, ImageCompareReportFile)
	diffPath := filepath.Join(outputDir, ImageCompareDiffFile)
	if len(item.Outputs) != 2 || item.Outputs[0] != reportPath || item.Outputs[1] != diffPath {
		t.Fatalf("outputs = %v", item.Outputs)
	}

	report := imageCompareReadReport(t, outputDir)
	if report.DiffImage != ImageCompareDiffFile || report.Metrics == nil {
		t.Fatalf("report = %+v", report)
	}
	metrics := report.Metrics
	if metrics.DiffPixels != 20*16 {
		t.Fatalf("diffPixels = %d, want %d", metrics.DiffPixels, 20*16)
	}
	if metrics.DiffRatio < 0.1 || metrics.DiffRatio > 0.11 {
		t.Fatalf("diffRatio = %v", metrics.DiffRatio)
	}
	if metrics.MAE <= 0 || metrics.RMSE <= 0 || metrics.PSNR == nil || metrics.SSIM >= 1 {
		t.Fatalf("metrics = %+v", metrics)
	}
	if metrics.DiffBounds == nil || *metrics.DiffBounds != (ImageCompareBounds{X: 10, Y: 12, Width: 20, Height: 16}) {
		t.Fatalf("diffBounds = %+v", metrics.DiffBounds)
	}

	file, err := os.Open(diffPath)
	if err != nil {
		t.Fatalf("open diff.png: %v", err)
	}
	diffImage, decodeErr := png.Decode(file)
	_ = file.Close()
	if decodeErr != nil {
		t.Fatalf("decode diff.png: %v", decodeErr)
	}
	if diffImage.Bounds().Dx() != 64 || diffImage.Bounds().Dy() != 48 {
		t.Fatalf("diff dimensions = %v", diffImage.Bounds())
	}
	changed := color.NRGBAModel.Convert(diffImage.At(15, 15)).(color.NRGBA)
	if changed.R < 200 || changed.G > 80 || changed.B > 80 || changed.A != 255 {
		t.Fatalf("changed diff pixel = %+v, want opaque red", changed)
	}
	unchanged := color.NRGBAModel.Convert(diffImage.At(0, 0)).(color.NRGBA)
	if unchanged.R != 255 || unchanged.G != 255 || unchanged.B != 255 || unchanged.A != 255 {
		t.Fatalf("unchanged diff pixel = %+v, want opaque white", unchanged)
	}
	if !strings.Contains(item.Message, "Images differ") {
		t.Fatalf("message = %q", item.Message)
	}
	if item.Details["diffImage"] != ImageCompareDiffFile {
		t.Fatalf("details diffImage = %+v", item.Details["diffImage"])
	}
}

func TestImageCompareToolThresholdBehavior(t *testing.T) {
	dir := t.TempDir()
	base := filepath.Join(dir, "original.png")
	revised := filepath.Join(dir, "revised.png")
	imageCompareWritePNG(t, base, 24, 24, imageCompareSolid(200, 200, 200))
	imageCompareWritePNG(t, revised, 24, 24, imageCompareSolid(210, 210, 210))

	withinDir := filepath.Join(dir, "within")
	if err := os.Mkdir(withinDir, 0o755); err != nil {
		t.Fatal(err)
	}
	item, execErr := NewImageCompareTool().ExecuteSingle(context.Background(), imageCompareTestRequest([]string{base, revised}, "single", withinDir, map[string]any{
		"threshold": 24,
	}))
	if execErr != nil {
		t.Fatalf("execute within threshold: %v", execErr)
	}
	report := imageCompareReadReport(t, item.OutputPath)
	if report.Metrics == nil || report.Metrics.DiffPixels != 0 || report.Metrics.MAE != 10 {
		t.Fatalf("within-threshold metrics = %+v", report.Metrics)
	}
	if report.Metrics.PSNR == nil {
		t.Fatal("within-threshold images differ, PSNR must be finite")
	}
	if report.DiffImage != "" {
		t.Fatalf("within-threshold diffImage = %q, want empty", report.DiffImage)
	}
	if _, err := os.Stat(filepath.Join(item.OutputPath, ImageCompareDiffFile)); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("within-threshold must not write diff.png, stat err = %v", err)
	}
	if !strings.Contains(strings.Join(report.Warnings, "\n"), "within the threshold") {
		t.Fatalf("warnings = %v", report.Warnings)
	}

	belowDir := filepath.Join(dir, "below")
	if err := os.Mkdir(belowDir, 0o755); err != nil {
		t.Fatal(err)
	}
	item, execErr = NewImageCompareTool().ExecuteSingle(context.Background(), imageCompareTestRequest([]string{base, revised}, "single", belowDir, map[string]any{
		"threshold": 5,
	}))
	if execErr != nil {
		t.Fatalf("execute below threshold: %v", execErr)
	}
	report = imageCompareReadReport(t, item.OutputPath)
	if report.Metrics == nil || report.Metrics.DiffPixels != 24*24 || report.DiffImage != ImageCompareDiffFile {
		t.Fatalf("below-threshold report = %+v", report)
	}
	if _, err := os.Stat(filepath.Join(item.OutputPath, ImageCompareDiffFile)); err != nil {
		t.Fatalf("below-threshold diff.png missing: %v", err)
	}
}

func TestImageCompareToolSizeMismatchReport(t *testing.T) {
	dir := t.TempDir()
	base := filepath.Join(dir, "original.png")
	revised := filepath.Join(dir, "revised.png")
	imageCompareWritePNG(t, base, 40, 30, imageCompareSolid(255, 255, 255))
	imageCompareWritePNG(t, revised, 32, 30, imageCompareSolid(255, 255, 255))

	item, execErr := NewImageCompareTool().ExecuteSingle(context.Background(), imageCompareTestRequest([]string{base, revised}, "single", "", nil))
	if execErr != nil {
		t.Fatalf("execute: %v", execErr)
	}
	if !item.Success || item.OutputCount != 1 {
		t.Fatalf("item = %+v", item)
	}
	report := imageCompareReadReport(t, item.OutputPath)
	if !report.SizeMismatch {
		t.Fatal("sizeMismatch = false, want true")
	}
	if report.Base.Width != 40 || report.Base.Height != 30 || report.Revised.Width != 32 || report.Revised.Height != 30 {
		t.Fatalf("dimensions = %+v / %+v", report.Base, report.Revised)
	}
	if report.Metrics != nil || report.DiffImage != "" {
		t.Fatalf("mismatch report must have no metrics or diff: %+v", report)
	}
	if !strings.Contains(strings.Join(report.Warnings, "\n"), "Image sizes differ") {
		t.Fatalf("warnings = %v", report.Warnings)
	}
	if _, err := os.Stat(filepath.Join(item.OutputPath, ImageCompareDiffFile)); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("mismatch must not write diff.png, stat err = %v", err)
	}
	if item.Details["sizeMismatch"] != true {
		t.Fatalf("details sizeMismatch = %+v", item.Details["sizeMismatch"])
	}
	if !strings.Contains(item.Message, "sizes differ") {
		t.Fatalf("message = %q", item.Message)
	}
}

func TestImageCompareToolJPEGSupport(t *testing.T) {
	dir := t.TempDir()
	base := filepath.Join(dir, "original.jpg")
	revised := filepath.Join(dir, "revised.jpg")
	imageCompareWriteJPEG(t, base, 32, 24, color.RGBA{R: 20, G: 120, B: 220, A: 255})
	imageCompareWriteJPEG(t, revised, 32, 24, color.RGBA{R: 20, G: 120, B: 220, A: 255})

	item, execErr := NewImageCompareTool().ExecuteSingle(context.Background(), imageCompareTestRequest([]string{base, revised}, "single", "", nil))
	if execErr != nil {
		t.Fatalf("execute JPEG compare: %v", execErr)
	}
	report := imageCompareReadReport(t, item.OutputPath)
	if report.Base.Name != "original.jpg" || report.Revised.Name != "revised.jpg" || report.SizeMismatch {
		t.Fatalf("report = %+v", report)
	}
	if report.Metrics == nil || report.Metrics.DiffPixels != 0 {
		t.Fatalf("metrics = %+v", report.Metrics)
	}
}

func TestImageCompareToolNeverOverwritesAndCleansStaging(t *testing.T) {
	dir := t.TempDir()
	base := filepath.Join(dir, "original.png")
	revised := filepath.Join(dir, "revised.png")
	imageCompareWritePNG(t, base, 20, 20, imageCompareSolid(255, 255, 255))
	imageCompareWritePNG(t, revised, 20, 20, imageCompareSolid(255, 255, 255))

	tool := NewImageCompareTool()
	request := imageCompareTestRequest([]string{base, revised}, "single", "", nil)
	plan, planErr := tool.Plan(context.Background(), request)
	if planErr != nil {
		t.Fatalf("plan: %v", planErr)
	}
	existing := plan.Outputs[0].OutputPath
	if err := os.Mkdir(existing, 0o755); err != nil {
		t.Fatalf("create race folder: %v", err)
	}
	marker := filepath.Join(existing, "marker.txt")
	if err := os.WriteFile(marker, []byte("keep"), 0o644); err != nil {
		t.Fatalf("write marker: %v", err)
	}

	items, execErr := tool.ExecutePlan(context.Background(), request, plan, nil)
	if execErr == nil || execErr.DetailCode != ErrorCodeImageCompareOutputExists {
		t.Fatalf("error = %+v, want %s", execErr, ErrorCodeImageCompareOutputExists)
	}
	if len(items) != 1 || items[0].Success {
		t.Fatalf("items = %+v, want one failed item", items)
	}
	if data, err := os.ReadFile(marker); err != nil || string(data) != "keep" {
		t.Fatalf("existing folder was modified: %q err=%v", data, err)
	}

	if err := os.Remove(marker); err != nil {
		t.Fatalf("remove marker: %v", err)
	}
	secondPlan, secondErr := tool.Plan(context.Background(), request)
	if secondErr != nil {
		t.Fatalf("second plan: %v", secondErr)
	}
	if secondPlan.Outputs[0].OutputPath != filepath.Join(dir, "original_compare-2") {
		t.Fatalf("second planned output = %q", secondPlan.Outputs[0].OutputPath)
	}
	secondItems, secondExecErr := tool.ExecutePlan(context.Background(), request, secondPlan, nil)
	if secondExecErr != nil || len(secondItems) != 1 || !secondItems[0].Success {
		t.Fatalf("second execute = items=%+v err=%v", secondItems, secondExecErr)
	}
	if _, err := os.Stat(filepath.Join(dir, "original_compare-2", ImageCompareReportFile)); err != nil {
		t.Fatalf("second output report missing: %v", err)
	}
	entries, _ := os.ReadDir(dir)
	for _, entry := range entries {
		if strings.HasPrefix(entry.Name(), ".fileforge-image-compare-") {
			t.Fatalf("staging folder leaked: %s", entry.Name())
		}
	}
}

func TestImageCompareToolCancellation(t *testing.T) {
	dir := t.TempDir()
	base := filepath.Join(dir, "original.png")
	revised := filepath.Join(dir, "revised.png")
	imageCompareWritePNG(t, base, 20, 20, imageCompareSolid(255, 255, 255))
	imageCompareWritePNG(t, revised, 20, 20, imageCompareSolid(255, 255, 255))

	tool := NewImageCompareTool()
	request := imageCompareTestRequest([]string{base, revised}, "single", "", nil)
	plan, planErr := tool.Plan(context.Background(), request)
	if planErr != nil {
		t.Fatalf("plan: %v", planErr)
	}

	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	items, execErr := tool.ExecutePlan(ctx, request, plan, nil)
	if execErr == nil || execErr.Code != "CANCELED" {
		t.Fatalf("error = %+v, want CANCELED", execErr)
	}
	if len(items) != 1 || items[0].Success {
		t.Fatalf("items = %+v", items)
	}
	plannedPath := filepath.Join(dir, "original_compare")
	if _, statErr := os.Stat(plannedPath); !errors.Is(statErr, os.ErrNotExist) {
		t.Fatalf("canceled execution created output (stat err = %v)", statErr)
	}
	entries, _ := os.ReadDir(dir)
	for _, entry := range entries {
		if strings.HasPrefix(entry.Name(), ".fileforge-image-compare-") {
			t.Fatalf("staging folder leaked after cancel: %s", entry.Name())
		}
	}
}

func TestImageCompareVerifyRejectsMissingOrCorruptDiff(t *testing.T) {
	dir := t.TempDir()
	report := ImageCompareReport{
		SchemaVersion: ImageCompareReportSchema,
		Base:          ImageCompareInput{Name: "a.png", Width: 4, Height: 4},
		Revised:       ImageCompareInput{Name: "b.png", Width: 4, Height: 4},
		Threshold:     24,
		Metrics:       &ImageCompareMetrics{DiffPixels: 1, DiffBounds: &ImageCompareBounds{Width: 1, Height: 1}},
		DiffImage:     ImageCompareDiffFile,
		Warnings:      []string{},
	}
	if _, writeErr := writeImageCompareReport(dir, report); writeErr != nil {
		t.Fatalf("write report: %v", writeErr)
	}
	if verifyErr := verifyImageCompareOutput(dir, report); verifyErr == nil || verifyErr.Code != ErrorCodeImageCompareVerifyFailed {
		t.Fatalf("verify missing diff = %+v, want %s", verifyErr, ErrorCodeImageCompareVerifyFailed)
	}
	if err := os.WriteFile(filepath.Join(dir, ImageCompareDiffFile), []byte("not a png"), 0o644); err != nil {
		t.Fatalf("write corrupt diff: %v", err)
	}
	if verifyErr := verifyImageCompareOutput(dir, report); verifyErr == nil || verifyErr.Code != ErrorCodeImageCompareVerifyFailed {
		t.Fatalf("verify corrupt diff = %+v, want %s", verifyErr, ErrorCodeImageCompareVerifyFailed)
	}
}

func TestImageCompareToolExecuteSinglePlanError(t *testing.T) {
	dir := t.TempDir()
	base := filepath.Join(dir, "original.png")
	imageCompareWritePNG(t, base, 20, 20, imageCompareSolid(255, 255, 255))

	item, jobErr := NewImageCompareTool().ExecuteSingle(context.Background(), imageCompareTestRequest([]string{base}, "single", "", nil))
	if jobErr == nil || jobErr.DetailCode != ErrorCodeImageCompareInputCount {
		t.Fatalf("single error = %+v, want %s", jobErr, ErrorCodeImageCompareInputCount)
	}
	if item.Success {
		t.Fatalf("item = %+v, want failure", item)
	}
}
