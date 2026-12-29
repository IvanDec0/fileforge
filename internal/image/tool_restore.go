package image

import (
	"context"
	"errors"
	"fmt"
	"path/filepath"
	"strings"

	"fileforge-desktop/internal/models"
	"fileforge-desktop/internal/outputplan"
	"fileforge-desktop/internal/toolchain"
)

const ToolIDImageRestore = "tool.image.restore"

const (
	imageRestoreOutputSuffix = "_restored"
	imageRestoreDefaultBlend = 70
	imageRestoreMaxImages    = 500

	// RestoreRuntimeMissingReason, RestoreModelMissingReason and
	// RestoreDetectorMissingReason are the user-facing degraded states. They
	// point at the managed toolchain installer.
	RestoreRuntimeMissingReason  = "The face restoration engine is not installed. Install the toolchain to download it."
	RestoreModelMissingReason    = "The face restoration model is missing or incomplete. Reinstall the toolchain to download it."
	RestoreDetectorMissingReason = "The face detection model used to locate faces is missing or incomplete. Reinstall the toolchain to download it."
)

// RestoreTool restores faces in photos locally with pinned ONNX models. The
// runner is injectable so tests can drive the exact process contract without
// Python.
type RestoreTool struct {
	runner RestoreCommandRunner
}

// restoreToolRuntime is the resolved managed ONNX runtime.
type restoreToolRuntime struct {
	PythonPath string
	DataDir    string
}

// restoreRequestOptions is the parsed, normalized option set.
type restoreRequestOptions struct {
	BlendPercent int
}

// restoreRequest is the parsed, normalized request.
type restoreRequest struct {
	mode       string
	inputPaths []string
	outputDir  string
	options    restoreRequestOptions
}

// preparedRestore is one resolved input/output pair plus the runtime, models
// and options captured at planning time.
type preparedRestore struct {
	inputPath    string
	outputPath   string
	runtime      restoreToolRuntime
	detectorPath string
	modelPath    string
	options      RestoreOptions
}

// resolveRestoreRuntime is a package variable so tests can simulate a missing
// runtime without touching the real application data directory.
var resolveRestoreRuntime = func() (restoreToolRuntime, *RestoreError) {
	dataDir, err := toolchain.DataDir()
	if err != nil {
		return restoreToolRuntime{}, &RestoreError{
			Code:    RestoreCodeRuntimeUnavailable,
			Message: RestoreRuntimeMissingReason,
			Cause:   err,
		}
	}

	return resolveRestoreRuntimeAt(dataDir)
}

// runRestore is the engine entry point used by the tool. Tests replace it to
// exercise planning, progress and error mapping without Python.
var runRestore = RestoreImages

func NewRestoreTool() *RestoreTool {
	return &RestoreTool{}
}

// NewRestoreToolWithRunner injects the process runner. nil keeps the real
// exec-based runner used in production.
func NewRestoreToolWithRunner(runner RestoreCommandRunner) *RestoreTool {
	return &RestoreTool{runner: runner}
}

func (t *RestoreTool) ID() string {
	return ToolIDImageRestore
}

func (t *RestoreTool) Capability() string {
	return ToolIDImageRestore
}

func (t *RestoreTool) Manifest() models.ToolManifest {
	return models.ToolManifest{
		ToolID:           t.ID(),
		Name:             "Restore Faces",
		Description:      "Restore faces in photos locally with pinned ONNX models",
		Domain:           "image",
		Capability:       t.Capability(),
		Version:          "1.0",
		SupportsSingle:   true,
		SupportsBatch:    true,
		InputExtensions:  append([]string(nil), restoreInputExtensions...),
		OutputExtensions: append([]string(nil), restoreInputExtensions...),
		RuntimeDeps:      []string{"restore", "restore-model", "anonymize-model"},
		Tags:             []string{"image", "restore", "restoration", "face", "faces", "onnx", "restoreformer"},
		ResourceClass:    "cpu",
		MaxWorkers:       1,
	}
}

func (t *RestoreTool) RuntimeState(_ context.Context) models.ToolRuntimeState {
	runtime, runtimeErr := resolveRestoreRuntime()
	if runtimeErr != nil {
		return models.ToolRuntimeState{
			Status:  "degraded",
			Healthy: false,
			Reason:  runtimeErr.Message,
		}
	}

	if _, modelErr := resolveManagedRestoreModel(runtime); modelErr != nil {
		return models.ToolRuntimeState{
			Status:  "degraded",
			Healthy: false,
			Reason:  modelErr.Message,
		}
	}
	if _, detectorErr := resolveManagedRestoreDetector(runtime); detectorErr != nil {
		return models.ToolRuntimeState{
			Status:  "degraded",
			Healthy: false,
			Reason:  detectorErr.Message,
		}
	}

	return models.ToolRuntimeState{Status: "enabled", Healthy: true}
}

func (t *RestoreTool) Validate(ctx context.Context, req models.JobRequest) *models.JobError {
	_, planErr := t.Plan(ctx, req)
	return planErr
}

// Plan validates the runtime, the models, the inputs and the options, then
// resolves one collision-safe <stem>_restored.<ext> destination per input
// without running Python.
func (t *RestoreTool) Plan(ctx context.Context, req models.JobRequest) (models.PlanJobResponse, *models.JobError) {
	plan, _, planErr := t.planRestoreRequest(ctx, req)
	return plan, planErr
}

func (t *RestoreTool) planRestoreRequest(_ context.Context, req models.JobRequest) (models.PlanJobResponse, []preparedRestore, *models.JobError) {
	parsed, parseErr := parseRestoreRequest(req)
	if parseErr != nil {
		plan, _ := planFailure(models.PlanJobResponse{Outputs: []models.PlannedOutput{}}, parseErr)
		return plan, nil, parseErr
	}

	return t.planParsedRestoreRequest(parsed)
}

// planParsedRestoreRequest resolves the runtime and both models once per job
// and builds every planned output plus the executor input.
func (t *RestoreTool) planParsedRestoreRequest(parsed restoreRequest) (models.PlanJobResponse, []preparedRestore, *models.JobError) {
	plan := models.PlanJobResponse{Outputs: []models.PlannedOutput{}}

	runtime, runtimeErr := resolveRestoreRuntime()
	if runtimeErr != nil {
		jobErr := restoreEngineJobError(runtimeErr, nil)
		failedPlan, _ := planFailure(plan, jobErr)

		return failedPlan, nil, jobErr
	}

	modelPath, modelErr := resolveManagedRestoreModel(runtime)
	if modelErr != nil {
		jobErr := restoreEngineJobError(modelErr, nil)
		failedPlan, _ := planFailure(plan, jobErr)

		return failedPlan, nil, jobErr
	}
	detectorPath, detectorErr := resolveManagedRestoreDetector(runtime)
	if detectorErr != nil {
		jobErr := restoreEngineJobError(detectorErr, nil)
		failedPlan, _ := planFailure(plan, jobErr)

		return failedPlan, nil, jobErr
	}

	inputWarnings := make([]string, 0)
	for _, inputPath := range parsed.inputPaths {
		if inputErr := ValidateRestoreInput(inputPath); inputErr != nil {
			jobErr := restoreEngineJobError(inputErr, map[string]any{"inputPath": inputPath})
			failedPlan, _ := planFailure(plan, jobErr)

			return failedPlan, nil, jobErr
		}
		meta, metaErr := readPlanImageMeta(inputPath)
		if metaErr != nil {
			jobErr := restoreEngineJobError(&RestoreError{
				Code:    RestoreCodeInvalidInput,
				Message: fmt.Sprintf("%s is not a readable image.", filepath.Base(inputPath)),
				Details: map[string]any{"inputPath": inputPath},
				Cause:   metaErr,
			}, map[string]any{"inputPath": inputPath})
			failedPlan, _ := planFailure(plan, jobErr)

			return failedPlan, nil, jobErr
		}
		pixels := int64(meta.Width) * int64(meta.Height)
		if pixels > restoreMaxImagePixels {
			jobErr := restoreEngineJobError(&RestoreError{
				Code: RestoreCodeInputTooLarge,
				Message: fmt.Sprintf(
					"%s is %d×%d px (%.1f MP). The limit is %.0f MP; choose a smaller image.",
					filepath.Base(inputPath), meta.Width, meta.Height,
					float64(pixels)/1_000_000,
					float64(restoreMaxImagePixels)/1_000_000,
				),
				Details: map[string]any{
					"inputPath": inputPath,
					"width":     meta.Width,
					"height":    meta.Height,
					"pixels":    pixels,
					"maxPixels": restoreMaxImagePixels,
				},
			}, map[string]any{"inputPath": inputPath})
			failedPlan, _ := planFailure(plan, jobErr)

			return failedPlan, nil, jobErr
		}
	}

	// Resolve and write-probe every effective destination now, so the plan never
	// promises a folder the executor cannot publish into.
	targetDirs := make([]string, len(parsed.inputPaths))
	validatedDirs := make(map[string]struct{}, len(parsed.inputPaths))
	for index, inputPath := range parsed.inputPaths {
		targetDir := parsed.outputDir
		if targetDir == "" {
			targetDir = filepath.Dir(inputPath)
		}
		targetDir = filepath.Clean(targetDir)
		targetDirs[index] = targetDir

		if _, checked := validatedDirs[targetDir]; checked {
			continue
		}
		validatedDirs[targetDir] = struct{}{}

		if dirErr := validateRembgOutputDir(targetDir); dirErr != nil {
			jobErr := restoreEngineJobError(restoreFromBackgroundError(dirErr), map[string]any{"outputDir": targetDir, "inputPath": inputPath})
			failedPlan, _ := planFailure(plan, jobErr)

			return failedPlan, nil, jobErr
		}
	}

	// Reserve every input path so an auto-derived output can never overwrite a
	// different input of the same batch.
	used := make(map[string]struct{}, len(parsed.inputPaths))
	for _, inputPath := range parsed.inputPaths {
		outputplan.MarkUsed(used, inputPath)
	}

	options := RestoreOptions{BlendPercent: parsed.options.BlendPercent}

	outputs := make([]models.PlannedOutput, 0, len(parsed.inputPaths))
	prepared := make([]preparedRestore, 0, len(parsed.inputPaths))
	warnings := make([]string, 0, len(parsed.inputPaths))

	for index, inputPath := range parsed.inputPaths {
		_, extension := restoreFormatForInput(inputPath)
		base := restoreOutputBaseName(inputPath)
		outputPath, adjusted := outputplan.UniqueFilePath(targetDirs[index], base, extension, used)

		output := models.PlannedOutput{
			InputPath:   inputPath,
			OutputPath:  outputPath,
			OutputKind:  imageOutputKindFile,
			OutputCount: 1,
		}
		if adjusted {
			output.Adjusted = true
			output.Warnings = append(output.Warnings, fmt.Sprintf(
				"%s is already in use. Saving as %s.",
				base+"."+extension,
				filepath.Base(outputPath),
			))
		}

		outputs = append(outputs, output)
		warnings = append(warnings, output.Warnings...)
		prepared = append(prepared, preparedRestore{
			inputPath:    inputPath,
			outputPath:   outputPath,
			runtime:      runtime,
			detectorPath: detectorPath,
			modelPath:    modelPath,
			options:      options,
		})
	}

	plan.Success = true
	plan.Message = restorePlanMessage(len(prepared))
	plan.Outputs = outputs
	plan.Warnings = append(warnings, inputWarnings...)
	plan.EffectiveOptions = map[string]any{
		"blendPercent": options.BlendPercent,
	}

	return plan, prepared, nil
}

// ExecuteSingle implements tools.SingleExecutor by delegating to the progress
// variant with a no-op callback.
func (t *RestoreTool) ExecuteSingle(ctx context.Context, req models.JobRequest) (models.JobResultItem, *models.JobError) {
	return t.ExecuteSingleWithProgress(ctx, req, nil)
}

// ExecuteSingleWithProgress resolves the plan once and executes exactly that
// plan, mapping bridge progress to job progress.
func (t *RestoreTool) ExecuteSingleWithProgress(ctx context.Context, req models.JobRequest, onProgress func(models.JobProgress)) (models.JobResultItem, *models.JobError) {
	inputPath := firstInputPath(req.InputPaths)

	plan, planErr := t.Plan(ctx, req)
	if planErr != nil {
		return imageFailureItem(inputPath, plannedOutputPath(plan), planErr), planErr
	}

	if onProgress != nil {
		onProgress(models.JobProgress{Current: 0, Total: 1, Stage: models.JobStatusRunning, Message: "restoring faces 1/1"})
	}

	items, execErr := t.ExecutePlan(ctx, req, plan, onProgress)
	if len(items) > 0 {
		return items[0], execErr
	}

	jobErr := execErr
	if jobErr == nil {
		jobErr = models.NewCanonicalJobError("IMAGE_RESTORE_EXECUTION", "face restoration returned no result", nil)
	}

	return imageFailureItem(inputPath, plannedOutputPath(plan), jobErr), jobErr
}

// ExecuteBatch plans the request once and then executes exactly that plan. It
// never re-resolves output paths from the request.
func (t *RestoreTool) ExecuteBatch(ctx context.Context, req models.JobRequest, onProgress func(models.JobProgress)) ([]models.JobResultItem, *models.JobError) {
	parsed, parseErr := parseRestoreRequest(req)
	if parseErr != nil {
		return nil, parseErr
	}
	if parsed.mode != "batch" {
		return nil, models.NewCanonicalJobError("IMAGE_RESTORE_MODE_INVALID", "mode must be batch", nil)
	}

	plan, planErr := t.Plan(ctx, req)
	if planErr != nil {
		return nil, planErr
	}

	return t.ExecutePlan(ctx, req, plan, onProgress)
}

// ExecutePlan restores faces for exactly the outputs resolved by Plan. The
// runtime and models are resolved once and the bridge runs in same-format
// chunks for the whole plan, so a reduced retry plan only processes the failed
// items.
func (t *RestoreTool) ExecutePlan(ctx context.Context, req models.JobRequest, plan models.PlanJobResponse, onProgress func(models.JobProgress)) ([]models.JobResultItem, *models.JobError) {
	total := len(plan.Outputs)
	if total == 0 {
		return nil, models.NewCanonicalJobError(RestoreCodeInvalidInput, "Choose at least one image to process.", nil)
	}

	runtime, runtimeErr := resolveRestoreRuntime()
	if runtimeErr != nil {
		return nil, restoreEngineJobError(runtimeErr, nil)
	}
	modelPath, modelErr := resolveManagedRestoreModel(runtime)
	if modelErr != nil {
		return nil, restoreEngineJobError(modelErr, nil)
	}
	detectorPath, detectorErr := resolveManagedRestoreDetector(runtime)
	if detectorErr != nil {
		return nil, restoreEngineJobError(detectorErr, nil)
	}

	blend := imageRestoreDefaultBlend
	if value, ok := numericOption(plan.EffectiveOptions, "blendPercent"); ok {
		blend = value
	}
	normalized, optionErr := NormalizeRestoreOptions(RestoreOptions{BlendPercent: blend})
	if optionErr != nil {
		return nil, restoreEngineJobError(optionErr, nil)
	}

	prepared := make([]preparedRestore, total)
	for index, planned := range plan.Outputs {
		prepared[index] = preparedRestore{
			inputPath:    planned.InputPath,
			outputPath:   planned.OutputPath,
			runtime:      runtime,
			detectorPath: detectorPath,
			modelPath:    modelPath,
			options:      normalized,
		}
	}

	return t.executePreparedRestore(ctx, req.Mode, prepared, onProgress)
}

// executePreparedRestore runs the bridge for the prepared items and maps its
// outcomes, progress, cancellations and per-item failures.
func (t *RestoreTool) executePreparedRestore(ctx context.Context, mode string, prepared []preparedRestore, onProgress func(models.JobProgress)) ([]models.JobResultItem, *models.JobError) {
	detailCode := "IMAGE_RESTORE_BATCH_ITEM"
	if mode == "single" {
		detailCode = "IMAGE_RESTORE_EXECUTION"
	}

	items := make([]RestoreItem, len(prepared))
	for index, item := range prepared {
		items[index] = RestoreItem{InputPath: item.inputPath, OutputPath: item.outputPath}
	}

	outcomes, execErr := runRestore(
		ctx,
		t.runner,
		prepared[0].runtime.PythonPath,
		prepared[0].detectorPath,
		prepared[0].modelPath,
		"",
		items,
		prepared[0].options,
		func(current, total int) {
			if onProgress == nil {
				return
			}
			onProgress(models.JobProgress{
				Current: current,
				Total:   total,
				Stage:   models.JobStatusRunning,
				Message: fmt.Sprintf("processed %d/%d", current, total),
			})
		},
	)

	// The engine rolls published outputs back on cancellation, so every planned
	// item is reported as cancelled rather than as a retryable failure.
	if restoreIsCancellation(execErr) {
		cancelled := restoreCancelledJobError(ctx, execErr)
		results := make([]models.JobResultItem, 0, len(prepared))
		for _, item := range prepared {
			results = append(results, imageFailureItem(item.inputPath, item.outputPath, cancelled))
		}

		return results, cancelled
	}

	if execErr == nil && len(outcomes) == 0 && mode == "single" {
		item := prepared[0]
		jobErr := models.NewCanonicalJobError(
			RestoreCodeProcessFailed,
			fmt.Sprintf("The face restoration engine produced no result for %s.", filepath.Base(item.inputPath)),
			map[string]any{"inputPath": item.inputPath, "outputPath": item.outputPath},
		)
		return []models.JobResultItem{imageFailureItem(item.inputPath, item.outputPath, jobErr)}, jobErr
	}

	outcomeByPath := make(map[string]RestoreOutcome, len(outcomes))
	for _, outcome := range outcomes {
		outcomeByPath[rembgPathKey(outcome.OutputPath)] = outcome
	}

	failures := make(map[int]RestoreItemFailure)
	var engineErr *RestoreError
	if execErr != nil {
		errors.As(execErr, &engineErr)
	}
	var failureDetails map[string]any
	if engineErr != nil {
		failureDetails = engineErr.Details
		for _, failure := range engineErr.Failures {
			failures[failure.Index] = failure
		}
	}

	results := make([]models.JobResultItem, 0, len(prepared))
	var firstErr *models.JobError

	for index, item := range prepared {
		if failure, failed := failures[index]; failed {
			jobErr := restoreFailureJobError(failure, item.inputPath, item.outputPath, failureDetails)
			if firstErr == nil {
				firstErr = jobErr
			}
			results = append(results, imageFailureItem(item.inputPath, item.outputPath, jobErr))
			continue
		}

		if outcome, ok := outcomeByPath[rembgPathKey(item.outputPath)]; ok {
			results = append(results, restoreSuccessItem(item, outcome))
			continue
		}

		jobErr := restoreExecutionError(ctx, detailCode, item, execErr)
		if firstErr == nil {
			firstErr = jobErr
		}
		results = append(results, imageFailureItem(item.inputPath, item.outputPath, jobErr))
	}

	return results, firstErr
}

func parseRestoreRequest(req models.JobRequest) (restoreRequest, *models.JobError) {
	mode := strings.TrimSpace(req.Mode)
	if mode != "single" && mode != "batch" {
		return restoreRequest{}, models.NewCanonicalJobError("IMAGE_RESTORE_MODE_INVALID", "mode must be single or batch", nil)
	}

	if len(req.InputPaths) == 0 {
		return restoreRequest{}, models.NewCanonicalJobError(RestoreCodeInvalidInput, "Choose at least one image to process.", nil)
	}
	if mode == "single" && len(req.InputPaths) != 1 {
		return restoreRequest{}, models.NewCanonicalJobError("IMAGE_RESTORE_SINGLE_INPUT_INVALID", "single mode requires exactly one input", nil)
	}
	if len(req.InputPaths) > imageRestoreMaxImages {
		return restoreRequest{}, models.NewCanonicalJobError(
			RestoreCodeInvalidInput,
			fmt.Sprintf("Process at most %d images at a time.", imageRestoreMaxImages),
			map[string]any{"count": len(req.InputPaths), "maxImages": imageRestoreMaxImages},
		)
	}

	inputPaths := make([]string, 0, len(req.InputPaths))
	for _, rawPath := range req.InputPaths {
		trimmed := strings.TrimSpace(rawPath)
		if trimmed == "" {
			return restoreRequest{}, models.NewCanonicalJobError(RestoreCodeInvalidInput, "inputPaths contains empty item", nil)
		}
		inputPaths = append(inputPaths, trimmed)
	}

	options, optionErr := restoreOptionsFromRequest(req.Options)
	if optionErr != nil {
		return restoreRequest{}, optionErr
	}

	outputDir := strings.TrimSpace(req.OutputDir)
	if outputDir == "" {
		outputDir = convertOptionString(req.Options, "outputDir")
	}

	return restoreRequest{
		mode:       mode,
		inputPaths: inputPaths,
		outputDir:  outputDir,
		options:    options,
	}, nil
}

func restoreOptionsFromRequest(options map[string]any) (restoreRequestOptions, *models.JobError) {
	parsed := restoreRequestOptions{BlendPercent: imageRestoreDefaultBlend}

	if optionSupplied(options, "blendPercent") {
		value, ok := upscaleWholeNumber(options, "blendPercent")
		if !ok {
			return restoreRequestOptions{}, models.NewCanonicalJobError(
				RestoreCodeInvalidOption,
				"options.blendPercent must be an integer between 0 and 100",
				map[string]any{"blendPercent": options["blendPercent"]},
			)
		}
		parsed.BlendPercent = value
	}
	if parsed.BlendPercent < 0 || parsed.BlendPercent > 100 {
		return restoreRequestOptions{}, models.NewCanonicalJobError(
			RestoreCodeInvalidOption,
			"options.blendPercent must be between 0 and 100",
			map[string]any{"blendPercent": parsed.BlendPercent},
		)
	}

	return parsed, nil
}

// resolveRestoreRuntimeAt resolves the managed runtime inside one data
// directory. It only stats files; it never starts Python.
func resolveRestoreRuntimeAt(dataDir string) (restoreToolRuntime, *RestoreError) {
	pythonPath, pythonOK := toolchain.ManagedRestorePythonPath(dataDir)
	if !pythonOK {
		return restoreToolRuntime{}, &RestoreError{
			Code:    RestoreCodeRuntimeUnavailable,
			Message: RestoreRuntimeMissingReason,
			Details: map[string]any{"pythonPath": pythonPath},
		}
	}

	if ready, reason := toolchain.ManagedRestoreRuntimeState(dataDir); !ready {
		return restoreToolRuntime{}, &RestoreError{
			Code:    RestoreCodeRuntimeUnavailable,
			Message: reason,
			Details: map[string]any{"pythonPath": pythonPath},
		}
	}

	return restoreToolRuntime{PythonPath: pythonPath, DataDir: dataDir}, nil
}

func resolveManagedRestoreModel(runtime restoreToolRuntime) (string, *RestoreError) {
	modelPath, modelOK := toolchain.ManagedRestoreModelPath(runtime.DataDir)
	if !modelOK {
		spec := toolchain.DefaultRestoreModelSpec()

		return "", &RestoreError{
			Code:    RestoreCodeModelUnavailable,
			Message: RestoreModelMissingReason,
			Details: map[string]any{
				"model":     spec.FileName,
				"sizeBytes": spec.SizeBytes,
			},
		}
	}

	return modelPath, nil
}

func resolveManagedRestoreDetector(runtime restoreToolRuntime) (string, *RestoreError) {
	detectorPath, detectorOK := toolchain.ManagedAnonymizeModelPath(runtime.DataDir)
	if !detectorOK {
		spec := toolchain.DefaultFaceModelSpec()

		return "", &RestoreError{
			Code:    RestoreCodeDetectorUnavailable,
			Message: RestoreDetectorMissingReason,
			Details: map[string]any{
				"detector":  spec.FileName,
				"sizeBytes": spec.SizeBytes,
			},
		}
	}

	return detectorPath, nil
}

func restoreOutputBaseName(inputPath string) string {
	stem := strings.TrimSpace(strings.TrimSuffix(filepath.Base(inputPath), filepath.Ext(inputPath)))
	if stem == "" {
		stem = "image"
	}

	return stem + imageRestoreOutputSuffix
}

func restorePlanMessage(count int) string {
	if count == 1 {
		return "Ready to restore faces in 1 image."
	}

	return fmt.Sprintf("Ready to restore faces in %d images.", count)
}

func restoreSuccessItem(item preparedRestore, outcome RestoreOutcome) models.JobResultItem {
	outputPath := item.outputPath
	if strings.TrimSpace(outcome.OutputPath) != "" {
		outputPath = outcome.OutputPath
	}

	return models.JobResultItem{
		InputPath:   item.inputPath,
		OutputPath:  outputPath,
		Outputs:     []string{outputPath},
		OutputCount: 1,
		Success:     true,
		Message:     restoreResultMessage(outcome),
	}
}

func restoreResultMessage(outcome RestoreOutcome) string {
	faceLabel := "faces"
	if outcome.Faces == 1 {
		faceLabel = "face"
	}

	return fmt.Sprintf("restored %d %s, %d×%d", outcome.Faces, faceLabel, outcome.Width, outcome.Height)
}

// restoreEngineJobError maps a typed engine failure to a canonical job error.
func restoreEngineJobError(restoreErr *RestoreError, extraDetails map[string]any) *models.JobError {
	details := make(map[string]any, len(extraDetails)+2)
	for key, value := range extraDetails {
		details[key] = value
	}
	for key, value := range restoreErr.Details {
		details[key] = value
	}
	if restoreErr.Cause != nil {
		details["error"] = restoreErr.Cause.Error()
	}

	switch restoreErr.Code {
	case RestoreCodeRuntimeUnavailable, RestoreCodeModelUnavailable, RestoreCodeDetectorUnavailable:
		return models.NewJobError(models.ErrorCodeRuntimeDepMissing, restoreErr.Code, restoreErr.Message, details)
	case RestoreCodeInputUnsupported:
		return models.NewJobError(models.ErrorCodeUnsupportedFormat, restoreErr.Code, restoreErr.Message, details)
	case RestoreCodeCancelled:
		return models.NewJobError(models.ErrorCodeCancelledByUser, restoreErr.Code, restoreErr.Message, details)
	case RestoreCodeInvalidInput,
		RestoreCodeInputNotFound,
		RestoreCodeInputTooLarge,
		RestoreCodeInvalidOption,
		RestoreCodeOutputInvalid,
		RestoreCodeOutputExists:
		return models.NewJobError(models.ErrorCodeValidationInvalidInput, restoreErr.Code, restoreErr.Message, details)
	default:
		return models.NewJobError(models.ErrorCodeExecIOTransient, restoreErr.Code, restoreErr.Message, details)
	}
}

func restoreFailureJobError(failure RestoreItemFailure, inputPath, outputPath string, extraDetails map[string]any) *models.JobError {
	if strings.TrimSpace(inputPath) == "" {
		inputPath = failure.InputPath
	}
	if strings.TrimSpace(outputPath) == "" {
		outputPath = failure.OutputPath
	}

	details := make(map[string]any, len(extraDetails)+3)
	for key, value := range extraDetails {
		details[key] = value
	}
	details["index"] = failure.Index
	details["inputPath"] = inputPath
	details["outputPath"] = outputPath
	if failure.Cause != nil {
		details["error"] = failure.Cause.Error()
	}

	return restoreEngineJobError(&RestoreError{
		Code:    failure.Code,
		Message: failure.Message,
	}, details)
}

// restoreExecutionError maps a failed execution to a job error. Cancellation
// wins over the generic code, including the last batch item.
func restoreExecutionError(ctx context.Context, detailCode string, item preparedRestore, execErr error) *models.JobError {
	if restoreIsCancellation(execErr) {
		return restoreCancelledJobError(ctx, execErr)
	}

	var restoreErr *RestoreError
	if errors.As(execErr, &restoreErr) {
		if len(restoreErr.Failures) == 1 {
			return restoreFailureJobError(restoreErr.Failures[0], item.inputPath, item.outputPath, restoreErr.Details)
		}

		return restoreEngineJobError(restoreErr, map[string]any{
			"inputPath":  item.inputPath,
			"outputPath": item.outputPath,
		})
	}

	details := map[string]any{"inputPath": item.inputPath, "outputPath": item.outputPath}
	if execErr != nil {
		details["error"] = execErr.Error()
	}

	return models.NewCanonicalJobError(detailCode, "Could not restore faces in the image.", details)
}

// restoreIsCancellation classifies only an error returned by the engine. A nil
// error is a successful run even when ctx was cancelled late.
func restoreIsCancellation(execErr error) bool {
	if execErr == nil {
		return false
	}

	var restoreErr *RestoreError
	if errors.As(execErr, &restoreErr) && restoreErr.Code == RestoreCodeCancelled {
		return true
	}

	return errors.Is(execErr, context.Canceled) || errors.Is(execErr, context.DeadlineExceeded)
}

func restoreCancelledJobError(ctx context.Context, execErr error) *models.JobError {
	var cause error = context.Canceled
	if ctx != nil && ctx.Err() != nil {
		cause = ctx.Err()
	}

	var details map[string]any
	var restoreErr *RestoreError
	if errors.As(execErr, &restoreErr) {
		if len(restoreErr.Details) > 0 {
			details = make(map[string]any, len(restoreErr.Details))
			for key, value := range restoreErr.Details {
				details[key] = value
			}
		}
		if cause == context.Canceled && restoreErr.Cause != nil {
			cause = restoreErr.Cause
		}
	}

	message := fmt.Errorf(OperationCancelledMsg, cause).Error()
	return models.NewCanonicalJobError(RestoreCodeCancelled, message, details)
}
