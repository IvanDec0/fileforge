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

func restoreTestRequest(mode string, inputPaths []string, options map[string]any) models.JobRequest {
	return models.JobRequest{
		ToolID:     ToolIDImageRestore,
		Mode:       mode,
		InputPaths: inputPaths,
		Options:    options,
	}
}

func withRestoreTestRuntime(t *testing.T) string {
	t.Helper()

	dataDir := t.TempDir()
	pythonPath := filepath.Join(dataDir, "python")
	if err := os.WriteFile(pythonPath, []byte("#!/bin/sh\n"), 0o755); err != nil {
		t.Fatalf("write fake interpreter: %v", err)
	}

	original := resolveRestoreRuntime
	resolveRestoreRuntime = func() (restoreToolRuntime, *RestoreError) {
		return restoreToolRuntime{PythonPath: pythonPath, DataDir: dataDir}, nil
	}
	t.Cleanup(func() {
		resolveRestoreRuntime = original
	})

	return dataDir
}

func stubRestoreRuntimeError(t *testing.T, runtimeErr *RestoreError) {
	t.Helper()

	original := resolveRestoreRuntime
	resolveRestoreRuntime = func() (restoreToolRuntime, *RestoreError) {
		return restoreToolRuntime{}, runtimeErr
	}
	t.Cleanup(func() {
		resolveRestoreRuntime = original
	})
}

// installManagedRestorePack writes the pinned model files the installer would
// place, so plan tests can exercise a fully installed pack without downloads.
func installManagedRestorePack(t *testing.T, dataDir string) {
	t.Helper()

	root := toolchain.ToolchainDir(dataDir)
	restoreSpec := toolchain.DefaultRestoreModelSpec()
	restorePath := filepath.Join(root, "restore", restoreSpec.FileName)
	writeSparseToolchainFile(t, restorePath, restoreSpec.SizeBytes)

	faceSpec := toolchain.DefaultFaceModelSpec()
	detectorPath := filepath.Join(root, "anonymize", faceSpec.FileName)
	writeSparseToolchainFile(t, detectorPath, faceSpec.SizeBytes)
}

func installManagedRestoreModel(t *testing.T, dataDir string) {
	t.Helper()

	root := toolchain.ToolchainDir(dataDir)
	restoreSpec := toolchain.DefaultRestoreModelSpec()
	restorePath := filepath.Join(root, "restore", restoreSpec.FileName)
	writeSparseToolchainFile(t, restorePath, restoreSpec.SizeBytes)
}

func writeSparseToolchainFile(t *testing.T, path string, size int64) {
	t.Helper()

	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatalf("create fixture dir for %s: %v", path, err)
	}
	if err := os.WriteFile(path, []byte("model"), 0o644); err != nil {
		t.Fatalf("write fixture %s: %v", path, err)
	}
	if err := os.Truncate(path, size); err != nil {
		t.Fatalf("size fixture %s: %v", path, err)
	}
}

type restoreEngineCapture struct {
	PythonPath   string
	DetectorPath string
	ModelPath    string
	WorkingDir   string
	Items        []RestoreItem
	Options      RestoreOptions
}

type restoreEngineFunc func(
	ctx context.Context,
	runner RestoreCommandRunner,
	pythonPath, detectorModelPath, restoreModelPath, workingDir string,
	items []RestoreItem,
	opts RestoreOptions,
	onProgress func(current, total int),
) ([]RestoreOutcome, error)

func stubRestoreEngine(t *testing.T, fn restoreEngineFunc) *[]restoreEngineCapture {
	t.Helper()

	captures := make([]restoreEngineCapture, 0, 1)
	previous := runRestore
	runRestore = func(
		ctx context.Context,
		runner RestoreCommandRunner,
		pythonPath, detectorModelPath, restoreModelPath, workingDir string,
		items []RestoreItem,
		opts RestoreOptions,
		onProgress func(current, total int),
	) ([]RestoreOutcome, error) {
		captures = append(captures, restoreEngineCapture{
			PythonPath:   pythonPath,
			DetectorPath: detectorModelPath,
			ModelPath:    restoreModelPath,
			WorkingDir:   workingDir,
			Items:        append([]RestoreItem{}, items...),
			Options:      opts,
		})

		return fn(ctx, runner, pythonPath, detectorModelPath, restoreModelPath, workingDir, items, opts, onProgress)
	}
	t.Cleanup(func() {
		runRestore = previous
	})

	return &captures
}

func TestRestoreToolManifest(t *testing.T) {
	tool := NewRestoreTool()
	manifest := tool.Manifest()

	if manifest.ToolID != "tool.image.restore" {
		t.Fatalf("tool id = %q, want tool.image.restore", manifest.ToolID)
	}
	if manifest.Name != "Restore Faces" {
		t.Fatalf("name = %q, want Restore Faces", manifest.Name)
	}
	if manifest.Description == "" {
		t.Fatal("expected a description")
	}
	if manifest.Domain != "image" {
		t.Fatalf("domain = %q, want image", manifest.Domain)
	}
	if manifest.Capability != ToolIDImageRestore {
		t.Fatalf("capability = %q, want %q", manifest.Capability, ToolIDImageRestore)
	}
	if manifest.Version != "1.0" {
		t.Fatalf("version = %q, want 1.0", manifest.Version)
	}
	if !manifest.SupportsSingle || !manifest.SupportsBatch {
		t.Fatalf("expected single and batch support, got %+v", manifest)
	}
	if !slices.Equal(manifest.InputExtensions, []string{"jpg", "jpeg", "png", "webp"}) {
		t.Fatalf("input extensions = %v", manifest.InputExtensions)
	}
	if !slices.Equal(manifest.OutputExtensions, []string{"jpg", "jpeg", "png", "webp"}) {
		t.Fatalf("output extensions = %v", manifest.OutputExtensions)
	}
	if !slices.Equal(manifest.RuntimeDeps, []string{"restore", "restore-model", "anonymize-model"}) {
		t.Fatalf("runtime dependencies = %v", manifest.RuntimeDeps)
	}
	if manifest.ResourceClass != "cpu" || manifest.MaxWorkers != 1 {
		t.Fatalf("resource profile = %q/%d, want cpu/1", manifest.ResourceClass, manifest.MaxWorkers)
	}
	for _, tag := range []string{"image", "restore", "restoration", "face", "faces", "onnx", "restoreformer"} {
		if !slices.Contains(manifest.Tags, tag) {
			t.Fatalf("expected tag %q in %v", tag, manifest.Tags)
		}
	}
	if tool.ID() != manifest.ToolID || tool.Capability() != manifest.Capability {
		t.Fatal("expected ID and Capability to match the manifest")
	}
}

func TestRestoreToolPlanDefaultsAndOutputNaming(t *testing.T) {
	dataDir := withRestoreTestRuntime(t)
	installManagedRestorePack(t, dataDir)

	input := filepath.Join(dataDir, "photo.png")
	writePlanPNG(t, input, 40, 30)
	second := filepath.Join(dataDir, "other.jpg")
	writeRestoreJPEG(t, second, 20, 10)

	stubRestoreEngine(t, func(context.Context, RestoreCommandRunner, string, string, string, string, []RestoreItem, RestoreOptions, func(int, int)) ([]RestoreOutcome, error) {
		t.Fatal("planning must not run the engine")
		return nil, nil
	})
	tool := NewRestoreTool()

	plan, planErr := tool.Plan(context.Background(), restoreTestRequest("single", []string{input}, nil))
	if planErr != nil {
		t.Fatalf("expected the plan to succeed, got %v", planErr)
	}
	if !plan.Success || len(plan.Outputs) != 1 {
		t.Fatalf("unexpected plan: %+v", plan)
	}
	wantOutput := filepath.Join(dataDir, "photo_restored.png")
	if plan.Outputs[0].OutputPath != wantOutput {
		t.Fatalf("planned output = %q, want %q", plan.Outputs[0].OutputPath, wantOutput)
	}
	if plan.Outputs[0].Adjusted {
		t.Fatalf("a fresh output must not be adjusted: %+v", plan.Outputs[0])
	}
	if got := plan.EffectiveOptions["blendPercent"]; got != 70 {
		t.Fatalf("effective blendPercent = %v, want 70", got)
	}
	if plan.Message != "Ready to restore faces in 1 image." {
		t.Fatalf("unexpected plan message: %q", plan.Message)
	}
	if _, statErr := os.Stat(wantOutput); !errors.Is(statErr, os.ErrNotExist) {
		t.Fatalf("planning must not write output, got %v", statErr)
	}

	plan, planErr = tool.Plan(context.Background(), restoreTestRequest("batch", []string{input, second}, map[string]any{"blendPercent": 35}))
	if planErr != nil {
		t.Fatalf("expected the batch plan to succeed, got %v", planErr)
	}
	if len(plan.Outputs) != 2 {
		t.Fatalf("expected two outputs, got %+v", plan.Outputs)
	}
	if got := filepath.Base(plan.Outputs[1].OutputPath); got != "other_restored.jpg" {
		t.Fatalf("second output = %q, want other_restored.jpg", got)
	}
	if got := plan.EffectiveOptions["blendPercent"]; got != 35 {
		t.Fatalf("effective blendPercent = %v, want 35", got)
	}
	if plan.Message != "Ready to restore faces in 2 images." {
		t.Fatalf("unexpected plan message: %q", plan.Message)
	}

	if state := tool.RuntimeState(context.Background()); state.Status != "enabled" || !state.Healthy {
		t.Fatalf("expected an enabled runtime state, got %+v", state)
	}

	// An explicit zero blend is valid and must not fall back to the default.
	plan, planErr = tool.Plan(context.Background(), restoreTestRequest("single", []string{input}, map[string]any{"blendPercent": 0}))
	if planErr != nil {
		t.Fatalf("expected blendPercent=0 to plan, got %v", planErr)
	}
	if got := plan.EffectiveOptions["blendPercent"]; got != 0 {
		t.Fatalf("effective blendPercent = %v, want 0", got)
	}
}

func TestRestoreToolPlanCollisionsAndInputReservation(t *testing.T) {
	dataDir := withRestoreTestRuntime(t)
	installManagedRestorePack(t, dataDir)

	existingInput := filepath.Join(dataDir, "a_restored.png")
	writePlanPNG(t, existingInput, 16, 12)
	input := filepath.Join(dataDir, "a.png")
	writePlanPNG(t, input, 40, 30)
	existingOutput := filepath.Join(dataDir, "a_restored.png")

	tool := NewRestoreTool()
	plan, planErr := tool.Plan(context.Background(), restoreTestRequest("batch", []string{input, existingInput}, nil))
	if planErr != nil {
		t.Fatalf("unexpected plan error: %v", planErr)
	}
	if len(plan.Outputs) != 2 {
		t.Fatalf("expected two planned outputs, got %+v", plan.Outputs)
	}
	if plan.Outputs[0].OutputPath != filepath.Join(dataDir, "a_restored-2.png") {
		t.Fatalf("first output = %q, want collision-safe a_restored-2.png", plan.Outputs[0].OutputPath)
	}
	if !plan.Outputs[0].Adjusted || len(plan.Outputs[0].Warnings) == 0 {
		t.Fatalf("expected the adjusted output to carry a warning: %+v", plan.Outputs[0])
	}
	if plan.Outputs[1].OutputPath != filepath.Join(dataDir, "a_restored_restored.png") {
		t.Fatalf("second output = %q", plan.Outputs[1].OutputPath)
	}
	if plan.Outputs[0].OutputPath == existingOutput || plan.Outputs[1].OutputPath == existingInput {
		t.Fatalf("planning must never overwrite an input or existing file: %+v", plan.Outputs)
	}
}

func TestRestoreToolRequestValidationCodes(t *testing.T) {
	dataDir := withRestoreTestRuntime(t)
	installManagedRestorePack(t, dataDir)
	first := filepath.Join(dataDir, "first.png")
	second := filepath.Join(dataDir, "second.png")
	writePlanPNG(t, first, 20, 10)
	writePlanPNG(t, second, 20, 10)

	tool := NewRestoreTool()
	tests := []struct {
		name       string
		mode       string
		inputs     []string
		wantDetail string
		wantCode   string
	}{
		{name: "missing inputs", mode: "single", inputs: nil, wantDetail: RestoreCodeInvalidInput, wantCode: models.ErrorCodeValidationInvalidInput},
		{name: "single with two inputs", mode: "single", inputs: []string{first, second}, wantDetail: "IMAGE_RESTORE_SINGLE_INPUT_INVALID", wantCode: models.ErrorCodeValidationInvalidInput},
		{name: "empty input item", mode: "batch", inputs: []string{first, " "}, wantDetail: RestoreCodeInvalidInput, wantCode: models.ErrorCodeValidationInvalidInput},
		{name: "invalid mode", mode: "", inputs: []string{first}, wantDetail: "IMAGE_RESTORE_MODE_INVALID", wantCode: models.ErrorCodeValidationInvalidInput},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			_, planErr := tool.Plan(context.Background(), restoreTestRequest(test.mode, test.inputs, nil))
			if planErr == nil {
				t.Fatal("expected the request to be rejected")
			}
			if planErr.Code != test.wantCode || planErr.DetailCode != test.wantDetail {
				t.Fatalf("got %s/%s, want %s/%s", planErr.Code, planErr.DetailCode, test.wantCode, test.wantDetail)
			}
		})
	}
}

func TestRestoreToolPlanRejectsInvalidBlend(t *testing.T) {
	dataDir := withRestoreTestRuntime(t)
	installManagedRestorePack(t, dataDir)
	input := filepath.Join(dataDir, "photo.png")
	writePlanPNG(t, input, 20, 10)

	tool := NewRestoreTool()
	tests := []struct {
		name    string
		options map[string]any
	}{
		{name: "negative", options: map[string]any{"blendPercent": -5}},
		{name: "above maximum", options: map[string]any{"blendPercent": 101}},
		{name: "fractional", options: map[string]any{"blendPercent": 50.5}},
		{name: "string", options: map[string]any{"blendPercent": "70"}},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			_, planErr := tool.Plan(context.Background(), restoreTestRequest("single", []string{input}, test.options))
			if planErr == nil {
				t.Fatal("expected invalid blendPercent to fail")
			}
			if planErr.Code != models.ErrorCodeValidationInvalidInput || planErr.DetailCode != RestoreCodeInvalidOption {
				t.Fatalf("unexpected error: %+v", planErr)
			}
		})
	}
}

func TestRestoreToolPlanRejectsUnsupportedAndMissingInputs(t *testing.T) {
	dataDir := withRestoreTestRuntime(t)
	installManagedRestorePack(t, dataDir)
	tool := NewRestoreTool()

	gif := filepath.Join(dataDir, "anim.gif")
	if err := os.WriteFile(gif, []byte("GIF89a"), 0o644); err != nil {
		t.Fatalf("write gif: %v", err)
	}
	_, planErr := tool.Plan(context.Background(), restoreTestRequest("single", []string{gif}, nil))
	if planErr == nil || planErr.Code != models.ErrorCodeUnsupportedFormat || planErr.DetailCode != RestoreCodeInputUnsupported {
		t.Fatalf("unexpected unsupported input error: %+v", planErr)
	}

	missing := filepath.Join(dataDir, "missing.png")
	_, planErr = tool.Plan(context.Background(), restoreTestRequest("single", []string{missing}, nil))
	if planErr == nil || planErr.Code != models.ErrorCodeValidationInvalidInput || planErr.DetailCode != RestoreCodeInputNotFound {
		t.Fatalf("unexpected missing input error: %+v", planErr)
	}
}

func TestRestoreToolPlanRejectsTooLargeImage(t *testing.T) {
	dataDir := withRestoreTestRuntime(t)
	installManagedRestorePack(t, dataDir)
	input := filepath.Join(dataDir, "photo.png")
	writePlanPNG(t, input, 8, 8)

	originalLimit := restoreMaxImagePixels
	restoreMaxImagePixels = 10
	t.Cleanup(func() {
		restoreMaxImagePixels = originalLimit
	})

	tool := NewRestoreTool()
	_, planErr := tool.Plan(context.Background(), restoreTestRequest("single", []string{input}, nil))
	if planErr == nil || planErr.Code != models.ErrorCodeValidationInvalidInput || planErr.DetailCode != RestoreCodeInputTooLarge {
		t.Fatalf("unexpected too-large error: %+v", planErr)
	}
}

func TestRestoreToolPlanRuntimeStates(t *testing.T) {
	input := filepath.Join(t.TempDir(), "photo.png")
	writePlanPNG(t, input, 40, 30)

	tests := []struct {
		name        string
		runtimeErr  *RestoreError
		installPack func(t *testing.T, dataDir string)
		wantStatus  string
		wantReason  string
		wantJobCode string
		wantDetail  string
		wantHealthy bool
	}{
		{
			name: "missing runtime",
			runtimeErr: &RestoreError{
				Code:    RestoreCodeRuntimeUnavailable,
				Message: RestoreRuntimeMissingReason,
			},
			wantStatus:  "degraded",
			wantReason:  RestoreRuntimeMissingReason,
			wantJobCode: models.ErrorCodeRuntimeDepMissing,
			wantDetail:  RestoreCodeRuntimeUnavailable,
			wantHealthy: false,
		},
		{
			name:        "missing model",
			installPack: func(*testing.T, string) {},
			wantStatus:  "degraded",
			wantReason:  RestoreModelMissingReason,
			wantJobCode: models.ErrorCodeRuntimeDepMissing,
			wantDetail:  RestoreCodeModelUnavailable,
			wantHealthy: false,
		},
		{
			name: "missing detector",
			installPack: func(t *testing.T, dataDir string) {
				installManagedRestoreModel(t, dataDir)
			},
			wantStatus:  "degraded",
			wantReason:  RestoreDetectorMissingReason,
			wantJobCode: models.ErrorCodeRuntimeDepMissing,
			wantDetail:  RestoreCodeDetectorUnavailable,
			wantHealthy: false,
		},
		{
			name: "ready",
			installPack: func(t *testing.T, dataDir string) {
				installManagedRestorePack(t, dataDir)
			},
			wantStatus:  "enabled",
			wantHealthy: true,
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			if test.runtimeErr != nil {
				stubRestoreRuntimeError(t, test.runtimeErr)
			} else {
				dataDir := withRestoreTestRuntime(t)
				test.installPack(t, dataDir)
			}
			tool := NewRestoreTool()

			state := tool.RuntimeState(context.Background())
			if state.Status != test.wantStatus || state.Healthy != test.wantHealthy {
				t.Fatalf("unexpected runtime state: %+v", state)
			}
			if state.Reason != test.wantReason {
				t.Fatalf("runtime reason = %q, want %q", state.Reason, test.wantReason)
			}

			plan, planErr := tool.Plan(context.Background(), restoreTestRequest("single", []string{input}, nil))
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

func TestRestoreToolPlanMissingPackDoesNotRunEngine(t *testing.T) {
	input := filepath.Join(t.TempDir(), "photo.png")
	writePlanPNG(t, input, 40, 30)

	stubRestoreRuntimeError(t, &RestoreError{
		Code:    RestoreCodeRuntimeUnavailable,
		Message: RestoreRuntimeMissingReason,
	})
	stubRestoreEngine(t, func(context.Context, RestoreCommandRunner, string, string, string, string, []RestoreItem, RestoreOptions, func(int, int)) ([]RestoreOutcome, error) {
		t.Fatal("a missing pack must never spawn Python")
		return nil, nil
	})
	tool := NewRestoreTool()

	plan, planErr := tool.Plan(context.Background(), restoreTestRequest("single", []string{input}, nil))
	if planErr == nil || planErr.DetailCode != RestoreCodeRuntimeUnavailable {
		t.Fatalf("expected the missing pack to fail, got %+v", planErr)
	}
	if plan.Success {
		t.Fatal("expected the failed plan to report failure")
	}
}

func TestRestoreToolExecuteSingleAndProgress(t *testing.T) {
	dataDir := withRestoreTestRuntime(t)
	installManagedRestorePack(t, dataDir)
	input := filepath.Join(dataDir, "photo.png")
	writePlanPNG(t, input, 40, 30)

	captures := stubRestoreEngine(t, func(ctx context.Context, runner RestoreCommandRunner, pythonPath, detectorModelPath, restoreModelPath, workingDir string, items []RestoreItem, opts RestoreOptions, onProgress func(int, int)) ([]RestoreOutcome, error) {
		onProgress(1, 1)
		return []RestoreOutcome{{OutputPath: items[0].OutputPath, Width: 40, Height: 30, Faces: 1}}, nil
	})
	tool := NewRestoreTool()

	var progress []models.JobProgress
	item, jobErr := tool.ExecuteSingleWithProgress(
		context.Background(),
		restoreTestRequest("single", []string{input}, map[string]any{"blendPercent": 65}),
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
	wantOutput := filepath.Join(dataDir, "photo_restored.png")
	if item.OutputPath != wantOutput {
		t.Fatalf("output path = %q, want %q", item.OutputPath, wantOutput)
	}
	if item.Message != "restored 1 face, 40×30" {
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
	if capture.Options.BlendPercent != 65 {
		t.Fatalf("blend = %d, want 65", capture.Options.BlendPercent)
	}
	if capture.DetectorPath == "" || capture.ModelPath == "" || capture.PythonPath == "" {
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
	if !slices.Contains(messages, "restoring faces 1/1") {
		t.Fatalf("expected the start message, got %v", messages)
	}
	if messages[len(messages)-1] != "processed 1/1" {
		t.Fatalf("expected the final progress to be processed 1/1, got %v", messages)
	}
}

func TestRestoreToolExecuteBatchPartialFailures(t *testing.T) {
	dataDir := withRestoreTestRuntime(t)
	installManagedRestorePack(t, dataDir)
	inputs := []string{
		filepath.Join(dataDir, "first.png"),
		filepath.Join(dataDir, "second.png"),
		filepath.Join(dataDir, "third.png"),
	}
	for _, input := range inputs {
		writePlanPNG(t, input, 40, 30)
	}

	captures := stubRestoreEngine(t, func(_ context.Context, _ RestoreCommandRunner, _, _, _ string, _ string, items []RestoreItem, _ RestoreOptions, onProgress func(int, int)) ([]RestoreOutcome, error) {
		onProgress(1, len(items))
		onProgress(2, len(items))
		onProgress(3, len(items))
		return []RestoreOutcome{
			{OutputPath: items[0].OutputPath, Width: 40, Height: 30, Faces: 2},
			{OutputPath: items[2].OutputPath, Width: 40, Height: 30, Faces: 0},
		}, &RestoreError{
			Code:    RestoreCodeBatchFailed,
			Message: "1 of 3 images could not be processed.",
			Failures: []RestoreItemFailure{{
				Index:      1,
				InputPath:  inputs[1],
				OutputPath: strings.Replace(inputs[1], "second.png", "second_restored.png", 1),
				Code:       RestoreCodeProcessFailed,
				Message:    "Could not restore faces in second.png.",
				Cause:      errors.New("raw onnxruntime error"),
			}},
		}
	})
	tool := NewRestoreTool()

	var progress []models.JobProgress
	items, jobErr := tool.ExecuteBatch(
		context.Background(),
		restoreTestRequest("batch", inputs, nil),
		func(update models.JobProgress) {
			progress = append(progress, update)
		},
	)
	if jobErr == nil {
		t.Fatal("expected the batch to report the item failure")
	}
	if jobErr.Code != models.ErrorCodeExecIOTransient || jobErr.DetailCode != RestoreCodeProcessFailed {
		t.Fatalf("unexpected job error: %+v", jobErr)
	}
	if len(items) != 3 {
		t.Fatalf("expected three result items, got %d", len(items))
	}
	if !items[0].Success || !items[2].Success || items[1].Success {
		t.Fatalf("expected isolated per-item failures, got %+v", items)
	}
	if items[0].Message != "restored 2 faces, 40×30" {
		t.Fatalf("unexpected first message %q", items[0].Message)
	}
	if items[2].Message != "restored 0 faces, 40×30" {
		t.Fatalf("unexpected third message %q", items[2].Message)
	}
	if items[1].Error == nil || items[1].Error.Details["error"] != "raw onnxruntime error" {
		t.Fatalf("expected the raw cause only in details, got %+v", items[1].Error)
	}
	if len(*captures) != 1 || len((*captures)[0].Items) != 3 {
		t.Fatalf("expected one engine call for the batch, got %+v", *captures)
	}
	if len(progress) != 3 {
		t.Fatalf("expected three bridge progress updates, got %+v", progress)
	}
	for index, update := range progress {
		if update.Current != index+1 || update.Total != 3 {
			t.Fatalf("progress %d = %+v", index, update)
		}
	}
}

func TestRestoreToolExecutePlanHonorsResolvedPlanAndBlend(t *testing.T) {
	dataDir := withRestoreTestRuntime(t)
	installManagedRestorePack(t, dataDir)
	input := filepath.Join(dataDir, "photo.png")
	writePlanPNG(t, input, 120, 90)

	captures := stubRestoreEngine(t, func(_ context.Context, _ RestoreCommandRunner, _, _, _ string, _ string, items []RestoreItem, _ RestoreOptions, _ func(int, int)) ([]RestoreOutcome, error) {
		return []RestoreOutcome{{OutputPath: items[0].OutputPath, Width: 120, Height: 90, Faces: 1}}, nil
	})
	tool := NewRestoreTool()

	request := restoreTestRequest("single", []string{input}, map[string]any{"blendPercent": 25})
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
	if got := (*captures)[0].Options.BlendPercent; got != 25 {
		t.Fatalf("engine blend = %d, want 25", got)
	}
}

func TestRestoreToolExecuteBatchRequiresBatchMode(t *testing.T) {
	dataDir := withRestoreTestRuntime(t)
	installManagedRestorePack(t, dataDir)
	input := filepath.Join(dataDir, "photo.png")
	writePlanPNG(t, input, 20, 10)

	tool := NewRestoreTool()
	_, jobErr := tool.ExecuteBatch(context.Background(), restoreTestRequest("single", []string{input}, nil), nil)
	if jobErr == nil || jobErr.Code != models.ErrorCodeValidationInvalidInput || jobErr.DetailCode != "IMAGE_RESTORE_MODE_INVALID" {
		t.Fatalf("unexpected batch mode error: %+v", jobErr)
	}
}

func TestRestoreToolExecuteSingleCancellation(t *testing.T) {
	dataDir := withRestoreTestRuntime(t)
	installManagedRestorePack(t, dataDir)
	input := filepath.Join(dataDir, "photo.png")
	writePlanPNG(t, input, 20, 10)

	stubRestoreEngine(t, func(context.Context, RestoreCommandRunner, string, string, string, string, []RestoreItem, RestoreOptions, func(int, int)) ([]RestoreOutcome, error) {
		return nil, newRestoreCancelled(context.Canceled)
	})
	tool := NewRestoreTool()

	item, jobErr := tool.ExecuteSingle(context.Background(), restoreTestRequest("single", []string{input}, nil))
	if jobErr == nil || jobErr.Code != models.ErrorCodeCancelledByUser || jobErr.DetailCode != RestoreCodeCancelled {
		t.Fatalf("unexpected cancellation error: %+v", jobErr)
	}
	if item.Success || item.Error == nil || item.Error.DetailCode != RestoreCodeCancelled {
		t.Fatalf("expected a failed cancelled item, got %+v", item)
	}
}

func TestResolveRestoreRuntimeAt(t *testing.T) {
	dataDir := t.TempDir()
	root := toolchain.ToolchainDir(dataDir)
	pythonPath, _ := toolchain.ManagedRestorePythonPath(dataDir)

	sitePackages := filepath.Join(root, "onnx-venv", "lib", "python3.11", "site-packages")
	if runtime.GOOS == "windows" {
		sitePackages = filepath.Join(root, "onnx-venv", "Lib", "site-packages")
	}
	readyMarker := filepath.Join(root, "onnx-venv.ready")

	if _, runtimeErr := resolveRestoreRuntimeAt(dataDir); runtimeErr == nil || runtimeErr.Code != RestoreCodeRuntimeUnavailable {
		t.Fatalf("expected %s without the venv, got %v", RestoreCodeRuntimeUnavailable, runtimeErr)
	}
	if err := os.MkdirAll(filepath.Dir(pythonPath), 0o755); err != nil {
		t.Fatalf("create venv dir: %v", err)
	}
	if err := os.WriteFile(pythonPath, []byte("#!/bin/sh\n"), 0o755); err != nil {
		t.Fatalf("write venv python: %v", err)
	}
	if _, runtimeErr := resolveRestoreRuntimeAt(dataDir); runtimeErr == nil || runtimeErr.Code != RestoreCodeRuntimeUnavailable || !strings.Contains(runtimeErr.Message, "Install / repair") {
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
	if _, runtimeErr := resolveRestoreRuntimeAt(dataDir); runtimeErr == nil || !strings.Contains(runtimeErr.Message, "not verified") {
		t.Fatalf("expected a missing .ready marker to be rejected, got %v", runtimeErr)
	}
	if err := os.WriteFile(readyMarker, []byte("ready"), 0o644); err != nil {
		t.Fatalf("write readiness marker: %v", err)
	}
	resolved, runtimeErr := resolveRestoreRuntimeAt(dataDir)
	if runtimeErr != nil {
		t.Fatalf("expected a ready runtime, got %v", runtimeErr)
	}
	if resolved.PythonPath != pythonPath || resolved.DataDir != dataDir {
		t.Fatalf("unexpected runtime paths: %+v", resolved)
	}
}
