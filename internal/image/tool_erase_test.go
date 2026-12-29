package image

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"

	"fileforge-desktop/internal/models"
	"fileforge-desktop/internal/toolchain"
)

const eraseTestRegions = `[{"x":0.1,"y":0.2,"w":0.3,"h":0.4}]`

func eraseTestRequest(mode string, inputPaths []string, options map[string]any) models.JobRequest {
	return models.JobRequest{
		ToolID:     ToolIDImageErase,
		Mode:       mode,
		InputPaths: inputPaths,
		Options:    options,
	}
}

func withEraseTestRuntime(t *testing.T) string {
	t.Helper()

	dataDir := t.TempDir()
	pythonPath := filepath.Join(dataDir, "python")
	if err := os.WriteFile(pythonPath, []byte("#!/bin/sh\n"), 0o755); err != nil {
		t.Fatalf("write fake interpreter: %v", err)
	}

	original := resolveEraseRuntime
	resolveEraseRuntime = func() (eraseToolRuntime, *EraseError) {
		return eraseToolRuntime{PythonPath: pythonPath, DataDir: dataDir}, nil
	}
	t.Cleanup(func() {
		resolveEraseRuntime = original
	})

	return dataDir
}

func stubEraseRuntimeError(t *testing.T, runtimeErr *EraseError) {
	t.Helper()

	original := resolveEraseRuntime
	resolveEraseRuntime = func() (eraseToolRuntime, *EraseError) {
		return eraseToolRuntime{}, runtimeErr
	}
	t.Cleanup(func() {
		resolveEraseRuntime = original
	})
}

// installManagedEraseModel writes the pinned model file the installer would
// place, so plan tests can exercise a fully installed pack without downloads.
func installManagedEraseModel(t *testing.T, dataDir string) string {
	t.Helper()

	root := toolchain.ToolchainDir(dataDir)
	spec := toolchain.DefaultEraseModelSpec()
	modelPath := filepath.Join(root, "erase", spec.FileName)
	writeSparseToolchainFile(t, modelPath, spec.SizeBytes)

	return modelPath
}

func installManagedErasePack(t *testing.T, dataDir string) {
	t.Helper()

	installManagedEraseModel(t, dataDir)
}

type eraseEngineCapture struct {
	PythonPath string
	ModelPath  string
	WorkingDir string
	Items      []EraseItem
	Options    EraseOptions
}

type eraseEngineFunc func(
	ctx context.Context,
	runner EraseCommandRunner,
	pythonPath, modelPath, workingDir string,
	items []EraseItem,
	opts EraseOptions,
	onProgress func(current, total int),
) ([]EraseOutcome, error)

func stubEraseEngine(t *testing.T, fn eraseEngineFunc) *[]eraseEngineCapture {
	t.Helper()

	captures := make([]eraseEngineCapture, 0, 1)
	previous := runErase
	runErase = func(
		ctx context.Context,
		runner EraseCommandRunner,
		pythonPath, modelPath, workingDir string,
		items []EraseItem,
		opts EraseOptions,
		onProgress func(current, total int),
	) ([]EraseOutcome, error) {
		captures = append(captures, eraseEngineCapture{
			PythonPath: pythonPath,
			ModelPath:  modelPath,
			WorkingDir: workingDir,
			Items:      append([]EraseItem{}, items...),
			Options:    EraseOptions{Regions: append([]EraseRegion{}, opts.Regions...)},
		})

		return fn(ctx, runner, pythonPath, modelPath, workingDir, items, opts, onProgress)
	}
	t.Cleanup(func() {
		runErase = previous
	})

	return &captures
}

func TestEraseToolManifest(t *testing.T) {
	tool := NewEraseTool()
	manifest := tool.Manifest()

	if manifest.ToolID != "tool.image.erase" {
		t.Fatalf("tool id = %q, want tool.image.erase", manifest.ToolID)
	}
	if manifest.Name != "Erase Objects" {
		t.Fatalf("name = %q, want Erase Objects", manifest.Name)
	}
	if manifest.Description == "" {
		t.Fatal("expected a description")
	}
	if manifest.Domain != "image" {
		t.Fatalf("domain = %q, want image", manifest.Domain)
	}
	if manifest.Capability != ToolIDImageErase {
		t.Fatalf("capability = %q, want %q", manifest.Capability, ToolIDImageErase)
	}
	if manifest.Version != "1.0" {
		t.Fatalf("version = %q, want 1.0", manifest.Version)
	}
	if !manifest.SupportsSingle || manifest.SupportsBatch {
		t.Fatalf("expected single-only support, got %+v", manifest)
	}
	if !slices.Equal(manifest.InputExtensions, []string{"jpg", "jpeg", "png", "webp"}) {
		t.Fatalf("input extensions = %v", manifest.InputExtensions)
	}
	if !slices.Equal(manifest.OutputExtensions, []string{"jpg", "jpeg", "png", "webp"}) {
		t.Fatalf("output extensions = %v", manifest.OutputExtensions)
	}
	if !slices.Equal(manifest.RuntimeDeps, []string{"erase", "erase-model"}) {
		t.Fatalf("runtime dependencies = %v", manifest.RuntimeDeps)
	}
	if manifest.ResourceClass != "cpu" || manifest.MaxWorkers != 1 {
		t.Fatalf("resource profile = %q/%d, want cpu/1", manifest.ResourceClass, manifest.MaxWorkers)
	}
	for _, tag := range []string{"image", "erase", "inpaint", "inpainting", "lama", "object", "remove", "onnx"} {
		if !slices.Contains(manifest.Tags, tag) {
			t.Fatalf("expected tag %q in %v", tag, manifest.Tags)
		}
	}
	if tool.ID() != manifest.ToolID || tool.Capability() != manifest.Capability {
		t.Fatal("expected ID and Capability to match the manifest")
	}
}

func TestEraseToolPlanDefaultsAndOutputNaming(t *testing.T) {
	dataDir := withEraseTestRuntime(t)
	installManagedErasePack(t, dataDir)

	input := filepath.Join(dataDir, "photo.png")
	writePlanPNG(t, input, 40, 30)

	stubEraseEngine(t, func(context.Context, EraseCommandRunner, string, string, string, []EraseItem, EraseOptions, func(int, int)) ([]EraseOutcome, error) {
		t.Fatal("planning must not run the engine")
		return nil, nil
	})
	tool := NewEraseTool()

	plan, planErr := tool.Plan(context.Background(), eraseTestRequest("single", []string{input}, map[string]any{"regions": eraseTestRegions}))
	if planErr != nil {
		t.Fatalf("expected the plan to succeed, got %v", planErr)
	}
	if !plan.Success || len(plan.Outputs) != 1 {
		t.Fatalf("unexpected plan: %+v", plan)
	}
	wantOutput := filepath.Join(dataDir, "photo_erased.png")
	if plan.Outputs[0].OutputPath != wantOutput {
		t.Fatalf("planned output = %q, want %q", plan.Outputs[0].OutputPath, wantOutput)
	}
	if plan.Outputs[0].Adjusted {
		t.Fatalf("a fresh output must not be adjusted: %+v", plan.Outputs[0])
	}
	if got := plan.EffectiveOptions["regions"]; got != eraseTestRegions {
		t.Fatalf("effective regions = %v, want %s", got, eraseTestRegions)
	}
	if plan.Message != "Ready to erase 1 region in 1 image." {
		t.Fatalf("unexpected plan message: %q", plan.Message)
	}
	if _, statErr := os.Stat(wantOutput); !errors.Is(statErr, os.ErrNotExist) {
		t.Fatalf("planning must not write output, got %v", statErr)
	}

	// A custom output folder is respected and the extension is preserved.
	outputDir := filepath.Join(dataDir, "out")
	if err := os.MkdirAll(outputDir, 0o755); err != nil {
		t.Fatalf("create output dir: %v", err)
	}
	jpegInput := filepath.Join(dataDir, "other.jpeg")
	writeEraseJPEG(t, jpegInput, 20, 10)
	plan, planErr = tool.Plan(context.Background(), models.JobRequest{
		ToolID:     ToolIDImageErase,
		Mode:       "single",
		InputPaths: []string{jpegInput},
		OutputDir:  outputDir,
		Options:    map[string]any{"regions": `[{"x":0,"y":0,"w":0.5,"h":0.5},{"x":0.5,"y":0.5,"w":0.5,"h":0.5}]`},
	})
	if planErr != nil {
		t.Fatalf("expected the jpeg plan to succeed, got %v", planErr)
	}
	if got := plan.Outputs[0].OutputPath; got != filepath.Join(outputDir, "other_erased.jpeg") {
		t.Fatalf("jpeg output = %q", got)
	}
	if plan.Message != "Ready to erase 2 regions in 1 image." {
		t.Fatalf("unexpected plan message: %q", plan.Message)
	}

	if state := tool.RuntimeState(context.Background()); state.Status != "enabled" || !state.Healthy {
		t.Fatalf("expected an enabled runtime state, got %+v", state)
	}
}

func TestEraseToolPlanCollisionsAndInputReservation(t *testing.T) {
	dataDir := withEraseTestRuntime(t)
	installManagedErasePack(t, dataDir)

	input := filepath.Join(dataDir, "photo.png")
	writePlanPNG(t, input, 40, 30)
	existingOutput := filepath.Join(dataDir, "photo_erased.png")
	writePlanPNG(t, existingOutput, 10, 10)

	tool := NewEraseTool()
	plan, planErr := tool.Plan(context.Background(), eraseTestRequest("single", []string{input}, map[string]any{"regions": eraseTestRegions}))
	if planErr != nil {
		t.Fatalf("unexpected plan error: %v", planErr)
	}
	if got := plan.Outputs[0].OutputPath; got != filepath.Join(dataDir, "photo_erased-2.png") {
		t.Fatalf("output = %q, want collision-safe photo_erased-2.png", got)
	}
	if !plan.Outputs[0].Adjusted || len(plan.Outputs[0].Warnings) == 0 {
		t.Fatalf("expected the adjusted output to carry a warning: %+v", plan.Outputs[0])
	}

	// An input whose own name would collide with an auto output is still
	// reserved so the tool can never overwrite it.
	erasedNamedInput := filepath.Join(dataDir, "a_erased.png")
	writePlanPNG(t, erasedNamedInput, 16, 12)
	plan, planErr = tool.Plan(context.Background(), eraseTestRequest("single", []string{erasedNamedInput}, map[string]any{"regions": eraseTestRegions}))
	if planErr != nil {
		t.Fatalf("unexpected plan error: %v", planErr)
	}
	if got := plan.Outputs[0].OutputPath; got != filepath.Join(dataDir, "a_erased_erased.png") {
		t.Fatalf("self-named output = %q", got)
	}
}

func TestEraseToolRequestValidationCodes(t *testing.T) {
	dataDir := withEraseTestRuntime(t)
	installManagedErasePack(t, dataDir)
	first := filepath.Join(dataDir, "first.png")
	second := filepath.Join(dataDir, "second.png")
	writePlanPNG(t, first, 20, 10)
	writePlanPNG(t, second, 20, 10)

	tool := NewEraseTool()
	tests := []struct {
		name       string
		mode       string
		inputs     []string
		options    map[string]any
		wantDetail string
		wantCode   string
	}{
		{name: "missing inputs", mode: "single", inputs: nil, options: map[string]any{"regions": eraseTestRegions}, wantDetail: EraseCodeInvalidInput, wantCode: models.ErrorCodeValidationInvalidInput},
		{name: "single with two inputs", mode: "single", inputs: []string{first, second}, options: map[string]any{"regions": eraseTestRegions}, wantDetail: "IMAGE_ERASE_SINGLE_INPUT_INVALID", wantCode: models.ErrorCodeValidationInvalidInput},
		{name: "empty input item", mode: "single", inputs: []string{" "}, options: map[string]any{"regions": eraseTestRegions}, wantDetail: EraseCodeInvalidInput, wantCode: models.ErrorCodeValidationInvalidInput},
		{name: "batch mode rejected", mode: "batch", inputs: []string{first}, options: map[string]any{"regions": eraseTestRegions}, wantDetail: "IMAGE_ERASE_MODE_INVALID", wantCode: models.ErrorCodeValidationInvalidInput},
		{name: "missing mode", mode: "", inputs: []string{first}, options: map[string]any{"regions": eraseTestRegions}, wantDetail: "IMAGE_ERASE_MODE_INVALID", wantCode: models.ErrorCodeValidationInvalidInput},
		{name: "missing regions", mode: "single", inputs: []string{first}, options: nil, wantDetail: EraseCodeRegionsInvalid, wantCode: models.ErrorCodeValidationInvalidInput},
		{name: "non-string regions", mode: "single", inputs: []string{first}, options: map[string]any{"regions": []any{map[string]any{"x": 0, "y": 0, "w": 1, "h": 1}}}, wantDetail: EraseCodeRegionsInvalid, wantCode: models.ErrorCodeValidationInvalidInput},
		{name: "malformed regions", mode: "single", inputs: []string{first}, options: map[string]any{"regions": "{"}, wantDetail: EraseCodeRegionsInvalid, wantCode: models.ErrorCodeValidationInvalidInput},
		{name: "regions out of bounds", mode: "single", inputs: []string{first}, options: map[string]any{"regions": `[{"x":0.9,"y":0,"w":0.2,"h":0.2}]`}, wantDetail: EraseCodeRegionsInvalid, wantCode: models.ErrorCodeValidationInvalidInput},
		{name: "zero width region", mode: "single", inputs: []string{first}, options: map[string]any{"regions": `[{"x":0,"y":0,"w":0,"h":0.2}]`}, wantDetail: EraseCodeRegionsInvalid, wantCode: models.ErrorCodeValidationInvalidInput},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			_, planErr := tool.Plan(context.Background(), eraseTestRequest(test.mode, test.inputs, test.options))
			if planErr == nil {
				t.Fatal("expected the request to be rejected")
			}
			if planErr.Code != test.wantCode || planErr.DetailCode != test.wantDetail {
				t.Fatalf("got %s/%s, want %s/%s", planErr.Code, planErr.DetailCode, test.wantCode, test.wantDetail)
			}
		})
	}
}

func TestEraseToolPlanRejectsInvalidRegionPayloads(t *testing.T) {
	dataDir := withEraseTestRuntime(t)
	installManagedErasePack(t, dataDir)
	input := filepath.Join(dataDir, "photo.png")
	writePlanPNG(t, input, 20, 10)

	tool := NewEraseTool()
	tooMany := "[" + strings.TrimSuffix(strings.Repeat(`{"x":0,"y":0,"w":0.1,"h":0.1},`, eraseMaxRegions+1), ",") + "]"
	oversized := `[{"x":0,"y":0,"w":0.5,"h":0.5}]` + strings.Repeat(" ", eraseMaxRegionsJSONBytes)
	tests := []struct {
		name    string
		options map[string]any
	}{
		{name: "empty array", options: map[string]any{"regions": "[]"}},
		{name: "too many", options: map[string]any{"regions": tooMany}},
		{name: "oversized", options: map[string]any{"regions": oversized}},
		{name: "null field", options: map[string]any{"regions": `[{"x":null,"y":0,"w":0.5,"h":0.5}]`}},
		{name: "unknown field", options: map[string]any{"regions": `[{"x":0,"y":0,"w":0.5,"h":0.5,"angle":1}]`}},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			_, planErr := tool.Plan(context.Background(), eraseTestRequest("single", []string{input}, test.options))
			if planErr == nil {
				t.Fatal("expected invalid regions to fail")
			}
			if planErr.Code != models.ErrorCodeValidationInvalidInput || planErr.DetailCode != EraseCodeRegionsInvalid {
				t.Fatalf("unexpected error: %+v", planErr)
			}
		})
	}
}

func TestEraseToolPlanRejectsUnsupportedAndMissingInputs(t *testing.T) {
	dataDir := withEraseTestRuntime(t)
	installManagedErasePack(t, dataDir)
	tool := NewEraseTool()
	options := map[string]any{"regions": eraseTestRegions}

	gif := filepath.Join(dataDir, "anim.gif")
	if err := os.WriteFile(gif, []byte("GIF89a"), 0o644); err != nil {
		t.Fatalf("write gif: %v", err)
	}
	_, planErr := tool.Plan(context.Background(), eraseTestRequest("single", []string{gif}, options))
	if planErr == nil || planErr.Code != models.ErrorCodeUnsupportedFormat || planErr.DetailCode != EraseCodeInputUnsupported {
		t.Fatalf("unexpected unsupported input error: %+v", planErr)
	}

	missing := filepath.Join(dataDir, "missing.png")
	_, planErr = tool.Plan(context.Background(), eraseTestRequest("single", []string{missing}, options))
	if planErr == nil || planErr.Code != models.ErrorCodeValidationInvalidInput || planErr.DetailCode != EraseCodeInputNotFound {
		t.Fatalf("unexpected missing input error: %+v", planErr)
	}
}

func TestEraseToolPlanRejectsTooLargeImage(t *testing.T) {
	dataDir := withEraseTestRuntime(t)
	installManagedErasePack(t, dataDir)
	input := filepath.Join(dataDir, "photo.png")
	writePlanPNG(t, input, 8, 8)

	originalLimit := eraseMaxImagePixels
	eraseMaxImagePixels = 10
	t.Cleanup(func() {
		eraseMaxImagePixels = originalLimit
	})

	tool := NewEraseTool()
	_, planErr := tool.Plan(context.Background(), eraseTestRequest("single", []string{input}, map[string]any{"regions": eraseTestRegions}))
	if planErr == nil || planErr.Code != models.ErrorCodeValidationInvalidInput || planErr.DetailCode != EraseCodeInputTooLarge {
		t.Fatalf("unexpected too-large error: %+v", planErr)
	}
}

func TestEraseToolPlanRuntimeStates(t *testing.T) {
	input := filepath.Join(t.TempDir(), "photo.png")
	writePlanPNG(t, input, 40, 30)
	options := map[string]any{"regions": eraseTestRegions}

	tests := []struct {
		name        string
		runtimeErr  *EraseError
		installPack func(t *testing.T, dataDir string)
		wantStatus  string
		wantReason  string
		wantJobCode string
		wantDetail  string
		wantHealthy bool
	}{
		{
			name: "missing runtime",
			runtimeErr: &EraseError{
				Code:    EraseCodeRuntimeUnavailable,
				Message: EraseRuntimeMissingReason,
			},
			wantStatus:  "degraded",
			wantReason:  EraseRuntimeMissingReason,
			wantJobCode: models.ErrorCodeRuntimeDepMissing,
			wantDetail:  EraseCodeRuntimeUnavailable,
			wantHealthy: false,
		},
		{
			name:        "missing model",
			installPack: func(*testing.T, string) {},
			wantStatus:  "degraded",
			wantReason:  EraseModelMissingReason,
			wantJobCode: models.ErrorCodeRuntimeDepMissing,
			wantDetail:  EraseCodeModelUnavailable,
			wantHealthy: false,
		},
		{
			name: "ready",
			installPack: func(t *testing.T, dataDir string) {
				installManagedErasePack(t, dataDir)
			},
			wantStatus:  "enabled",
			wantHealthy: true,
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			if test.runtimeErr != nil {
				stubEraseRuntimeError(t, test.runtimeErr)
			} else {
				dataDir := withEraseTestRuntime(t)
				test.installPack(t, dataDir)
			}
			tool := NewEraseTool()

			state := tool.RuntimeState(context.Background())
			if state.Status != test.wantStatus || state.Healthy != test.wantHealthy {
				t.Fatalf("unexpected runtime state: %+v", state)
			}
			if state.Reason != test.wantReason {
				t.Fatalf("runtime reason = %q, want %q", state.Reason, test.wantReason)
			}

			plan, planErr := tool.Plan(context.Background(), eraseTestRequest("single", []string{input}, options))
			if test.runtimeErr == nil && test.wantHealthy {
				if planErr != nil {
					t.Fatalf("expected the plan to succeed, got %v", planErr)
				}
				return
			}
			if planErr == nil {
				t.Fatal("expected the plan to fail without the pack")
			}
			if planErr.Code != test.wantJobCode || planErr.DetailCode != test.wantDetail {
				t.Fatalf("got %s/%s, want %s/%s", planErr.Code, planErr.DetailCode, test.wantJobCode, test.wantDetail)
			}
			if planErr.Message != test.wantReason {
				t.Fatalf("message = %q, want %q", planErr.Message, test.wantReason)
			}
			if plan.Success {
				t.Fatal("expected the failed plan to report failure")
			}
		})
	}
}

func TestEraseToolPlanMissingPackDoesNotRunEngine(t *testing.T) {
	input := filepath.Join(t.TempDir(), "photo.png")
	writePlanPNG(t, input, 40, 30)

	stubEraseRuntimeError(t, &EraseError{
		Code:    EraseCodeRuntimeUnavailable,
		Message: EraseRuntimeMissingReason,
	})
	stubEraseEngine(t, func(context.Context, EraseCommandRunner, string, string, string, []EraseItem, EraseOptions, func(int, int)) ([]EraseOutcome, error) {
		t.Fatal("a missing pack must never spawn Python")
		return nil, nil
	})
	tool := NewEraseTool()

	plan, planErr := tool.Plan(context.Background(), eraseTestRequest("single", []string{input}, map[string]any{"regions": eraseTestRegions}))
	if planErr == nil || planErr.DetailCode != EraseCodeRuntimeUnavailable {
		t.Fatalf("expected the missing pack to fail, got %+v", planErr)
	}
	if plan.Success {
		t.Fatal("expected the failed plan to report failure")
	}
}

func TestEraseToolExecuteSingleAndProgress(t *testing.T) {
	dataDir := withEraseTestRuntime(t)
	installManagedErasePack(t, dataDir)
	input := filepath.Join(dataDir, "photo.png")
	writePlanPNG(t, input, 40, 30)

	captures := stubEraseEngine(t, func(_ context.Context, _ EraseCommandRunner, _, _, _ string, items []EraseItem, _ EraseOptions, onProgress func(int, int)) ([]EraseOutcome, error) {
		onProgress(1, 1)
		return []EraseOutcome{{OutputPath: items[0].OutputPath, Width: 40, Height: 30, Regions: 2}}, nil
	})
	tool := NewEraseTool()

	var progress []models.JobProgress
	item, jobErr := tool.ExecuteSingleWithProgress(
		context.Background(),
		eraseTestRequest("single", []string{input}, map[string]any{"regions": eraseTestRegions}),
		func(update models.JobProgress) {
			progress = append(progress, update)
		},
	)
	if jobErr != nil {
		t.Fatalf("expected the single run to succeed, got %v", jobErr)
	}
	if !item.Success {
		t.Fatalf("expected a successful result item, got %+v", item)
	}
	wantOutput := filepath.Join(dataDir, "photo_erased.png")
	if item.OutputPath != wantOutput {
		t.Fatalf("output path = %q, want %q", item.OutputPath, wantOutput)
	}
	if item.Message != "erased 2 regions, 40×30" {
		t.Fatalf("unexpected result message %q", item.Message)
	}
	if !slices.Equal(item.Outputs, []string{item.OutputPath}) || item.OutputCount != 1 {
		t.Fatalf("unexpected outputs: %+v", item)
	}

	if len(*captures) != 1 {
		t.Fatalf("expected one engine call, got %d", len(*captures))
	}
	capture := (*captures)[0]
	if capture.WorkingDir != "" {
		t.Fatalf("expected the OS temp workspace, got %q", capture.WorkingDir)
	}
	if len(capture.Options.Regions) != 1 || capture.Options.Regions[0] != (EraseRegion{X: 0.1, Y: 0.2, W: 0.3, H: 0.4}) {
		t.Fatalf("unexpected regions: %+v", capture.Options.Regions)
	}
	if capture.ModelPath == "" || capture.PythonPath == "" {
		t.Fatalf("expected resolved runtime and model paths, got %+v", capture)
	}
	if len(capture.Items) != 1 || capture.Items[0].InputPath != input || capture.Items[0].OutputPath != wantOutput {
		t.Fatalf("unexpected items: %+v", capture.Items)
	}

	messages := make([]string, 0, len(progress))
	for _, update := range progress {
		messages = append(messages, update.Message)
		if update.Total != 1 {
			t.Fatalf("expected total 1, got %+v", update)
		}
	}
	if !slices.Contains(messages, "erasing objects 1/1") {
		t.Fatalf("expected the start message, got %v", messages)
	}
	if messages[len(messages)-1] != "processed 1/1" {
		t.Fatalf("expected the final progress to be processed 1/1, got %v", messages)
	}
}

func TestEraseToolExecutePlanHonorsResolvedPlanAndRegions(t *testing.T) {
	dataDir := withEraseTestRuntime(t)
	installManagedErasePack(t, dataDir)
	input := filepath.Join(dataDir, "photo.png")
	writePlanPNG(t, input, 120, 90)

	captures := stubEraseEngine(t, func(_ context.Context, _ EraseCommandRunner, _, _, _ string, items []EraseItem, _ EraseOptions, _ func(int, int)) ([]EraseOutcome, error) {
		return []EraseOutcome{{OutputPath: items[0].OutputPath, Width: 120, Height: 90, Regions: 1}}, nil
	})
	tool := NewEraseTool()

	request := eraseTestRequest("single", []string{input}, map[string]any{"regions": `[{"x":0.25,"y":0.25,"w":0.5,"h":0.5}]`})
	plan, planErr := tool.Plan(context.Background(), request)
	if planErr != nil {
		t.Fatalf("expected the plan to succeed, got %v", planErr)
	}

	plannedOutput := filepath.Join(dataDir, "resolved-plan.png")
	plan.Outputs[0].OutputPath = plannedOutput

	items, execErr := tool.ExecutePlan(context.Background(), request, plan, nil)
	if execErr != nil {
		t.Fatalf("expected the planned run to succeed, got %v", execErr)
	}
	if len(items) != 1 || !items[0].Success || items[0].OutputPath != plannedOutput {
		t.Fatalf("expected a success item at %q, got %+v", plannedOutput, items)
	}
	if len(*captures) != 1 || len((*captures)[0].Items) != 1 {
		t.Fatalf("expected one engine call with one item, got %+v", *captures)
	}
	if got := (*captures)[0].Items[0].OutputPath; got != plannedOutput {
		t.Fatalf("expected the engine to run the planned output %q, got %q", plannedOutput, got)
	}
	if got := (*captures)[0].Options.Regions; len(got) != 1 || got[0] != (EraseRegion{X: 0.25, Y: 0.25, W: 0.5, H: 0.5}) {
		t.Fatalf("engine regions = %+v", got)
	}
}

func TestEraseToolExecuteSingleCancellation(t *testing.T) {
	dataDir := withEraseTestRuntime(t)
	installManagedErasePack(t, dataDir)
	input := filepath.Join(dataDir, "photo.png")
	writePlanPNG(t, input, 20, 10)

	stubEraseEngine(t, func(context.Context, EraseCommandRunner, string, string, string, []EraseItem, EraseOptions, func(int, int)) ([]EraseOutcome, error) {
		return nil, newEraseCancelled(context.Canceled)
	})
	tool := NewEraseTool()

	item, jobErr := tool.ExecuteSingle(context.Background(), eraseTestRequest("single", []string{input}, map[string]any{"regions": eraseTestRegions}))
	if jobErr == nil || jobErr.Code != models.ErrorCodeCancelledByUser || jobErr.DetailCode != EraseCodeCancelled {
		t.Fatalf("unexpected cancellation error: %+v", jobErr)
	}
	if item.Success || item.Error == nil || item.Error.DetailCode != EraseCodeCancelled {
		t.Fatalf("expected a failed cancelled item, got %+v", item)
	}
}

func TestEraseToolExecuteSingleMapsPerItemFailure(t *testing.T) {
	dataDir := withEraseTestRuntime(t)
	installManagedErasePack(t, dataDir)
	input := filepath.Join(dataDir, "photo.png")
	writePlanPNG(t, input, 20, 10)

	stubEraseEngine(t, func(_ context.Context, _ EraseCommandRunner, _, _, _ string, items []EraseItem, _ EraseOptions, _ func(int, int)) ([]EraseOutcome, error) {
		return nil, &EraseError{
			Code:    EraseCodeOutputExists,
			Message: "output already exists",
			Failures: []EraseItemFailure{{
				Index:      0,
				InputPath:  items[0].InputPath,
				OutputPath: items[0].OutputPath,
				Code:       EraseCodeOutputExists,
				Message:    "photo_erased.png already exists. Choose another name.",
			}},
		}
	})
	tool := NewEraseTool()

	item, jobErr := tool.ExecuteSingle(context.Background(), eraseTestRequest("single", []string{input}, map[string]any{"regions": eraseTestRegions}))
	if jobErr == nil || jobErr.Code != models.ErrorCodeValidationInvalidInput || jobErr.DetailCode != EraseCodeOutputExists {
		t.Fatalf("unexpected output-exists error: %+v", jobErr)
	}
	if item.Success || item.Error == nil || item.Error.DetailCode != EraseCodeOutputExists {
		t.Fatalf("expected a failed item, got %+v", item)
	}
}

func TestEraseToolExecuteSingleVerifyFailure(t *testing.T) {
	dataDir := withEraseTestRuntime(t)
	installManagedErasePack(t, dataDir)
	input := filepath.Join(dataDir, "photo.png")
	writePlanPNG(t, input, 20, 10)

	stubEraseEngine(t, func(_ context.Context, _ EraseCommandRunner, _, _, _ string, items []EraseItem, _ EraseOptions, _ func(int, int)) ([]EraseOutcome, error) {
		return nil, &EraseError{
			Code:    EraseCodeVerifyFailed,
			Message: "the bridge output is invalid",
			Failures: []EraseItemFailure{{
				Index:      0,
				InputPath:  items[0].InputPath,
				OutputPath: items[0].OutputPath,
				Code:       EraseCodeVerifyFailed,
				Message:    "The object erase engine produced an invalid image.",
				Cause:      errors.New("dimension mismatch"),
			}},
		}
	})
	tool := NewEraseTool()

	item, jobErr := tool.ExecuteSingle(context.Background(), eraseTestRequest("single", []string{input}, map[string]any{"regions": eraseTestRegions}))
	if jobErr == nil || jobErr.DetailCode != EraseCodeVerifyFailed {
		t.Fatalf("unexpected verify error: %+v", jobErr)
	}
	if item.Success || item.Error == nil || item.Error.Details["error"] != "dimension mismatch" {
		t.Fatalf("expected the raw cause in details, got %+v", item.Error)
	}
}

func TestResolveEraseRuntimeAt(t *testing.T) {
	dataDir := t.TempDir()
	root := toolchain.ToolchainDir(dataDir)
	pythonPath, _ := toolchain.ManagedErasePythonPath(dataDir)

	sitePackages := filepath.Join(root, "onnx-venv", "lib", "python3.11", "site-packages")
	if runtime.GOOS == "windows" {
		sitePackages = filepath.Join(root, "onnx-venv", "Lib", "site-packages")
	}
	readyMarker := filepath.Join(root, "onnx-venv.ready")

	if _, runtimeErr := resolveEraseRuntimeAt(dataDir); runtimeErr == nil || runtimeErr.Code != EraseCodeRuntimeUnavailable {
		t.Fatalf("expected %s without the venv, got %v", EraseCodeRuntimeUnavailable, runtimeErr)
	}
	if err := os.MkdirAll(filepath.Dir(pythonPath), 0o755); err != nil {
		t.Fatalf("create venv dir: %v", err)
	}
	if err := os.WriteFile(pythonPath, []byte("#!/bin/sh\n"), 0o755); err != nil {
		t.Fatalf("write venv python: %v", err)
	}
	if _, runtimeErr := resolveEraseRuntimeAt(dataDir); runtimeErr == nil || runtimeErr.Code != EraseCodeRuntimeUnavailable || !strings.Contains(runtimeErr.Message, "Install / repair") {
		t.Fatalf("expected a venv without packages to be rejected, got %v", runtimeErr)
	}
	if err := os.MkdirAll(filepath.Join(sitePackages, "rembg"), 0o755); err != nil {
		t.Fatalf("create rembg package dir: %v", err)
	}
	if err := os.WriteFile(filepath.Join(sitePackages, "rembg", "__init__.py"), []byte("# rembg\n"), 0o644); err != nil {
		t.Fatalf("write rembg package marker: %v", err)
	}
	for _, receipt := range []string{"onnxruntime-1.32.0.dist-info", "numpy-2.3.5.dist-info", "pillow-12.3.0.dist-info"} {
		if err := os.MkdirAll(filepath.Join(sitePackages, receipt), 0o755); err != nil {
			t.Fatalf("create %s: %v", receipt, err)
		}
	}
	if _, runtimeErr := resolveEraseRuntimeAt(dataDir); runtimeErr == nil || !strings.Contains(runtimeErr.Message, "not verified") {
		t.Fatalf("expected a missing .ready marker to be rejected, got %v", runtimeErr)
	}
	if err := os.WriteFile(readyMarker, []byte("ready"), 0o644); err != nil {
		t.Fatalf("write readiness marker: %v", err)
	}
	resolved, runtimeErr := resolveEraseRuntimeAt(dataDir)
	if runtimeErr != nil {
		t.Fatalf("expected a ready runtime, got %v", runtimeErr)
	}
	if resolved.PythonPath != pythonPath || resolved.DataDir != dataDir {
		t.Fatalf("unexpected runtime paths: %+v", resolved)
	}
}
