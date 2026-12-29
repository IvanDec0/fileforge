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

const ToolIDImageErase = "tool.image.erase"

const (
	// EraseRuntimeMissingReason and EraseModelMissingReason are the user-facing
	// degraded states. They point at the managed toolchain installer.
	EraseRuntimeMissingReason = "The object erase engine is not installed. Install the toolchain to download it."
	EraseModelMissingReason   = "The object erase model is missing or incomplete. Reinstall the toolchain to download it."
)

// EraseTool erases objects from a single photo locally with the pinned LaMa
// ONNX model. The runner is injectable so tests can drive the exact process
// contract without Python.
type EraseTool struct {
	runner EraseCommandRunner
}

// eraseToolRuntime is the resolved managed ONNX runtime.
type eraseToolRuntime struct {
	PythonPath string
	DataDir    string
}

// eraseRequestOptions is the parsed, normalized option set.
type eraseRequestOptions struct {
	Regions     []EraseRegion
	RegionsJSON string
}

// eraseRequest is the parsed, normalized request.
type eraseRequest struct {
	mode      string
	inputPath string
	outputDir string
	options   eraseRequestOptions
}

// preparedErase is one resolved input/output pair plus the runtime, model and
// options captured at planning time.
type preparedErase struct {
	inputPath  string
	outputPath string
	runtime    eraseToolRuntime
	modelPath  string
	options    EraseOptions
}

// resolveEraseRuntime is a package variable so tests can simulate a missing
// runtime without touching the real application data directory.
var resolveEraseRuntime = func() (eraseToolRuntime, *EraseError) {
	dataDir, err := toolchain.DataDir()
	if err != nil {
		return eraseToolRuntime{}, &EraseError{
			Code:    EraseCodeRuntimeUnavailable,
			Message: EraseRuntimeMissingReason,
			Cause:   err,
		}
	}

	return resolveEraseRuntimeAt(dataDir)
}

// runErase is the engine entry point used by the tool. Tests replace it to
// exercise planning, progress and error mapping without Python.
var runErase = EraseImages

func NewEraseTool() *EraseTool {
	return &EraseTool{}
}

// NewEraseToolWithRunner injects the process runner. nil keeps the real
// exec-based runner used in production.
func NewEraseToolWithRunner(runner EraseCommandRunner) *EraseTool {
	return &EraseTool{runner: runner}
}

func (t *EraseTool) ID() string {
	return ToolIDImageErase
}

func (t *EraseTool) Capability() string {
	return ToolIDImageErase
}

func (t *EraseTool) Manifest() models.ToolManifest {
	return models.ToolManifest{
		ToolID:           t.ID(),
		Name:             "Erase Objects",
		Description:      "Erase objects from photos locally with a pinned LaMa inpainting model",
		Domain:           "image",
		Capability:       t.Capability(),
		Version:          "1.0",
		SupportsSingle:   true,
		SupportsBatch:    false,
		InputExtensions:  append([]string(nil), eraseInputExtensions...),
		OutputExtensions: append([]string(nil), eraseInputExtensions...),
		RuntimeDeps:      []string{"erase", "erase-model"},
		Tags:             []string{"image", "erase", "inpaint", "inpainting", "lama", "object", "remove", "onnx"},
		ResourceClass:    "cpu",
		MaxWorkers:       1,
	}
}

func (t *EraseTool) RuntimeState(_ context.Context) models.ToolRuntimeState {
	runtime, runtimeErr := resolveEraseRuntime()
	if runtimeErr != nil {
		return models.ToolRuntimeState{
			Status:  "degraded",
			Healthy: false,
			Reason:  runtimeErr.Message,
		}
	}

	if _, modelErr := resolveManagedEraseModel(runtime); modelErr != nil {
		return models.ToolRuntimeState{
			Status:  "degraded",
			Healthy: false,
			Reason:  modelErr.Message,
		}
	}

	return models.ToolRuntimeState{Status: "enabled", Healthy: true}
}

func (t *EraseTool) Validate(ctx context.Context, req models.JobRequest) *models.JobError {
	_, planErr := t.Plan(ctx, req)
	return planErr
}

// Plan validates the runtime, the model, the single input and the normalized
// regions, then resolves one collision-safe <stem>_erased.<ext> destination
// without running Python.
func (t *EraseTool) Plan(ctx context.Context, req models.JobRequest) (models.PlanJobResponse, *models.JobError) {
	plan, _, planErr := t.planEraseRequest(ctx, req)
	return plan, planErr
}

func (t *EraseTool) planEraseRequest(_ context.Context, req models.JobRequest) (models.PlanJobResponse, []preparedErase, *models.JobError) {
	parsed, parseErr := parseEraseRequest(req)
	if parseErr != nil {
		plan, _ := planFailure(models.PlanJobResponse{Outputs: []models.PlannedOutput{}}, parseErr)
		return plan, nil, parseErr
	}

	return t.planParsedEraseRequest(parsed)
}

// planParsedEraseRequest resolves the runtime and model once per job and
// builds the planned output plus the executor input.
func (t *EraseTool) planParsedEraseRequest(parsed eraseRequest) (models.PlanJobResponse, []preparedErase, *models.JobError) {
	plan := models.PlanJobResponse{Outputs: []models.PlannedOutput{}}

	runtime, runtimeErr := resolveEraseRuntime()
	if runtimeErr != nil {
		jobErr := eraseEngineJobError(runtimeErr, nil)
		failedPlan, _ := planFailure(plan, jobErr)

		return failedPlan, nil, jobErr
	}

	modelPath, modelErr := resolveManagedEraseModel(runtime)
	if modelErr != nil {
		jobErr := eraseEngineJobError(modelErr, nil)
		failedPlan, _ := planFailure(plan, jobErr)

		return failedPlan, nil, jobErr
	}

	inputPath := parsed.inputPath
	if inputErr := ValidateEraseInput(inputPath); inputErr != nil {
		jobErr := eraseEngineJobError(inputErr, map[string]any{"inputPath": inputPath})
		failedPlan, _ := planFailure(plan, jobErr)

		return failedPlan, nil, jobErr
	}
	meta, metaErr := readPlanImageMeta(inputPath)
	if metaErr != nil {
		jobErr := eraseEngineJobError(&EraseError{
			Code:    EraseCodeInvalidInput,
			Message: fmt.Sprintf("%s is not a readable image.", filepath.Base(inputPath)),
			Details: map[string]any{"inputPath": inputPath},
			Cause:   metaErr,
		}, map[string]any{"inputPath": inputPath})
		failedPlan, _ := planFailure(plan, jobErr)

		return failedPlan, nil, jobErr
	}
	pixels := int64(meta.Width) * int64(meta.Height)
	if pixels > eraseMaxImagePixels {
		jobErr := eraseEngineJobError(&EraseError{
			Code: EraseCodeInputTooLarge,
			Message: fmt.Sprintf(
				"%s is %d×%d px (%.1f MP). The limit is %.0f MP; choose a smaller image.",
				filepath.Base(inputPath), meta.Width, meta.Height,
				float64(pixels)/1_000_000,
				float64(eraseMaxImagePixels)/1_000_000,
			),
			Details: map[string]any{
				"inputPath": inputPath,
				"width":     meta.Width,
				"height":    meta.Height,
				"pixels":    pixels,
				"maxPixels": eraseMaxImagePixels,
			},
		}, map[string]any{"inputPath": inputPath})
		failedPlan, _ := planFailure(plan, jobErr)

		return failedPlan, nil, jobErr
	}

	targetDir := parsed.outputDir
	if targetDir == "" {
		targetDir = filepath.Dir(inputPath)
	}
	targetDir = filepath.Clean(targetDir)
	if dirErr := validateRembgOutputDir(targetDir); dirErr != nil {
		jobErr := eraseEngineJobError(eraseFromBackgroundError(dirErr), map[string]any{"outputDir": targetDir, "inputPath": inputPath})
		failedPlan, _ := planFailure(plan, jobErr)

		return failedPlan, nil, jobErr
	}

	used := make(map[string]struct{}, 1)
	outputplan.MarkUsed(used, inputPath)
	_, extension := eraseFormatForInput(inputPath)
	base := eraseOutputBaseName(inputPath)
	outputPath, adjusted := outputplan.UniqueFilePath(targetDir, base, extension, used)

	output := models.PlannedOutput{
		InputPath:   inputPath,
		OutputPath:  outputPath,
		OutputKind:  imageOutputKindFile,
		OutputCount: 1,
	}
	warnings := make([]string, 0)
	if adjusted {
		output.Adjusted = true
		output.Warnings = append(output.Warnings, fmt.Sprintf(
			"%s is already in use. Saving as %s.",
			base+"."+extension,
			filepath.Base(outputPath),
		))
		warnings = append(warnings, output.Warnings...)
	}

	options := EraseOptions{Regions: append([]EraseRegion(nil), parsed.options.Regions...)}
	prepared := []preparedErase{{
		inputPath:  inputPath,
		outputPath: outputPath,
		runtime:    runtime,
		modelPath:  modelPath,
		options:    options,
	}}

	plan.Success = true
	plan.Message = erasePlanMessage(len(options.Regions))
	plan.Outputs = []models.PlannedOutput{output}
	plan.Warnings = warnings
	plan.EffectiveOptions = map[string]any{
		"regions": parsed.options.RegionsJSON,
	}

	return plan, prepared, nil
}

// ExecuteSingle implements tools.SingleExecutor by delegating to the progress
// variant with a no-op callback.
func (t *EraseTool) ExecuteSingle(ctx context.Context, req models.JobRequest) (models.JobResultItem, *models.JobError) {
	return t.ExecuteSingleWithProgress(ctx, req, nil)
}

// ExecuteSingleWithProgress resolves the plan once and executes exactly that
// plan, mapping bridge progress to job progress.
func (t *EraseTool) ExecuteSingleWithProgress(ctx context.Context, req models.JobRequest, onProgress func(models.JobProgress)) (models.JobResultItem, *models.JobError) {
	inputPath := firstInputPath(req.InputPaths)

	plan, planErr := t.Plan(ctx, req)
	if planErr != nil {
		return imageFailureItem(inputPath, plannedOutputPath(plan), planErr), planErr
	}

	if onProgress != nil {
		onProgress(models.JobProgress{Current: 0, Total: 1, Stage: models.JobStatusRunning, Message: "erasing objects 1/1"})
	}

	items, execErr := t.ExecutePlan(ctx, req, plan, onProgress)
	if len(items) > 0 {
		return items[0], execErr
	}

	jobErr := execErr
	if jobErr == nil {
		jobErr = models.NewCanonicalJobError("IMAGE_ERASE_EXECUTION", "object erase returned no result", nil)
	}

	return imageFailureItem(inputPath, plannedOutputPath(plan), jobErr), jobErr
}

// ExecutePlan erases objects for exactly the output resolved by Plan.
func (t *EraseTool) ExecutePlan(ctx context.Context, req models.JobRequest, plan models.PlanJobResponse, onProgress func(models.JobProgress)) ([]models.JobResultItem, *models.JobError) {
	total := len(plan.Outputs)
	if total == 0 {
		return nil, models.NewCanonicalJobError(EraseCodeInvalidInput, "Choose an image to process.", nil)
	}

	runtime, runtimeErr := resolveEraseRuntime()
	if runtimeErr != nil {
		return nil, eraseEngineJobError(runtimeErr, nil)
	}
	modelPath, modelErr := resolveManagedEraseModel(runtime)
	if modelErr != nil {
		return nil, eraseEngineJobError(modelErr, nil)
	}

	regionsJSON := convertOptionString(plan.EffectiveOptions, "regions")
	if regionsJSON == "" {
		parsed, optionErr := eraseOptionsFromRequest(req.Options)
		if optionErr != nil {
			return nil, optionErr
		}
		regionsJSON = parsed.RegionsJSON
	}
	regions, regionErr := ParseEraseRegionsJSON(regionsJSON)
	if regionErr != nil {
		return nil, eraseEngineJobError(regionErr, nil)
	}
	normalized, optionErr := NormalizeEraseOptions(EraseOptions{Regions: regions})
	if optionErr != nil {
		return nil, eraseEngineJobError(optionErr, nil)
	}

	prepared := make([]preparedErase, total)
	for index, planned := range plan.Outputs {
		prepared[index] = preparedErase{
			inputPath:  planned.InputPath,
			outputPath: planned.OutputPath,
			runtime:    runtime,
			modelPath:  modelPath,
			options:    normalized,
		}
	}

	return t.executePreparedErase(ctx, req.Mode, prepared, onProgress)
}

// executePreparedErase runs the bridge for the prepared items and maps its
// outcomes, progress, cancellations and per-item failures.
func (t *EraseTool) executePreparedErase(ctx context.Context, mode string, prepared []preparedErase, onProgress func(models.JobProgress)) ([]models.JobResultItem, *models.JobError) {
	detailCode := "IMAGE_ERASE_BATCH_ITEM"
	if mode == "single" {
		detailCode = "IMAGE_ERASE_EXECUTION"
	}

	items := make([]EraseItem, len(prepared))
	for index, item := range prepared {
		items[index] = EraseItem{InputPath: item.inputPath, OutputPath: item.outputPath}
	}

	outcomes, execErr := runErase(
		ctx,
		t.runner,
		prepared[0].runtime.PythonPath,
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
	if eraseIsCancellation(execErr) {
		cancelled := eraseCancelledJobError(ctx, execErr)
		results := make([]models.JobResultItem, 0, len(prepared))
		for _, item := range prepared {
			results = append(results, imageFailureItem(item.inputPath, item.outputPath, cancelled))
		}

		return results, cancelled
	}

	if execErr == nil && len(outcomes) == 0 && mode == "single" {
		item := prepared[0]
		jobErr := models.NewCanonicalJobError(
			EraseCodeProcessFailed,
			fmt.Sprintf("The object erase engine produced no result for %s.", filepath.Base(item.inputPath)),
			map[string]any{"inputPath": item.inputPath, "outputPath": item.outputPath},
		)
		return []models.JobResultItem{imageFailureItem(item.inputPath, item.outputPath, jobErr)}, jobErr
	}

	outcomeByPath := make(map[string]EraseOutcome, len(outcomes))
	for _, outcome := range outcomes {
		outcomeByPath[rembgPathKey(outcome.OutputPath)] = outcome
	}

	failures := make(map[int]EraseItemFailure)
	var engineErr *EraseError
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
			jobErr := eraseFailureJobError(failure, item.inputPath, item.outputPath, failureDetails)
			if firstErr == nil {
				firstErr = jobErr
			}
			results = append(results, imageFailureItem(item.inputPath, item.outputPath, jobErr))
			continue
		}

		if outcome, ok := outcomeByPath[rembgPathKey(item.outputPath)]; ok {
			results = append(results, eraseSuccessItem(item, outcome))
			continue
		}

		jobErr := eraseExecutionError(ctx, detailCode, item, execErr)
		if firstErr == nil {
			firstErr = jobErr
		}
		results = append(results, imageFailureItem(item.inputPath, item.outputPath, jobErr))
	}

	return results, firstErr
}

func parseEraseRequest(req models.JobRequest) (eraseRequest, *models.JobError) {
	mode := strings.TrimSpace(req.Mode)
	if mode != "single" {
		return eraseRequest{}, models.NewCanonicalJobError("IMAGE_ERASE_MODE_INVALID", "mode must be single", nil)
	}

	if len(req.InputPaths) == 0 {
		return eraseRequest{}, models.NewCanonicalJobError(EraseCodeInvalidInput, "Choose an image to process.", nil)
	}
	if len(req.InputPaths) != 1 {
		return eraseRequest{}, models.NewCanonicalJobError(
			"IMAGE_ERASE_SINGLE_INPUT_INVALID",
			"single mode requires exactly one input",
			map[string]any{"count": len(req.InputPaths)},
		)
	}

	inputPath := strings.TrimSpace(req.InputPaths[0])
	if inputPath == "" {
		return eraseRequest{}, models.NewCanonicalJobError(EraseCodeInvalidInput, "inputPaths contains empty item", nil)
	}

	options, optionErr := eraseOptionsFromRequest(req.Options)
	if optionErr != nil {
		return eraseRequest{}, optionErr
	}

	outputDir := strings.TrimSpace(req.OutputDir)
	if outputDir == "" {
		outputDir = convertOptionString(req.Options, "outputDir")
	}

	return eraseRequest{
		mode:      mode,
		inputPath: inputPath,
		outputDir: outputDir,
		options:   options,
	}, nil
}

func eraseOptionsFromRequest(options map[string]any) (eraseRequestOptions, *models.JobError) {
	if !optionSupplied(options, "regions") {
		return eraseRequestOptions{}, models.NewCanonicalJobError(
			EraseCodeRegionsInvalid,
			"options.regions is required",
			nil,
		)
	}
	raw, ok := options["regions"].(string)
	if !ok {
		return eraseRequestOptions{}, models.NewCanonicalJobError(
			EraseCodeRegionsInvalid,
			"options.regions must be a JSON string",
			map[string]any{"type": fmt.Sprintf("%T", options["regions"])},
		)
	}
	regions, regionErr := ParseEraseRegionsJSON(raw)
	if regionErr != nil {
		return eraseRequestOptions{}, eraseEngineJobError(regionErr, nil)
	}
	encoded, encodeErr := EncodeEraseRegions(regions)
	if encodeErr != nil {
		return eraseRequestOptions{}, models.NewCanonicalJobError(
			EraseCodeInvalidOption,
			"could not encode the erase regions",
			map[string]any{"error": encodeErr.Error()},
		)
	}

	return eraseRequestOptions{Regions: regions, RegionsJSON: encoded}, nil
}

// resolveEraseRuntimeAt resolves the managed runtime inside one data
// directory. It only stats files; it never starts Python.
func resolveEraseRuntimeAt(dataDir string) (eraseToolRuntime, *EraseError) {
	pythonPath, pythonOK := toolchain.ManagedErasePythonPath(dataDir)
	if !pythonOK {
		return eraseToolRuntime{}, &EraseError{
			Code:    EraseCodeRuntimeUnavailable,
			Message: EraseRuntimeMissingReason,
			Details: map[string]any{"pythonPath": pythonPath},
		}
	}

	if ready, reason := toolchain.ManagedEraseRuntimeState(dataDir); !ready {
		return eraseToolRuntime{}, &EraseError{
			Code:    EraseCodeRuntimeUnavailable,
			Message: reason,
			Details: map[string]any{"pythonPath": pythonPath},
		}
	}

	return eraseToolRuntime{PythonPath: pythonPath, DataDir: dataDir}, nil
}

func resolveManagedEraseModel(runtime eraseToolRuntime) (string, *EraseError) {
	modelPath, modelOK := toolchain.ManagedEraseModelPath(runtime.DataDir)
	if !modelOK {
		spec := toolchain.DefaultEraseModelSpec()

		return "", &EraseError{
			Code:    EraseCodeModelUnavailable,
			Message: EraseModelMissingReason,
			Details: map[string]any{
				"model":     spec.FileName,
				"sizeBytes": spec.SizeBytes,
			},
		}
	}

	return modelPath, nil
}

func eraseOutputBaseName(inputPath string) string {
	stem := strings.TrimSpace(strings.TrimSuffix(filepath.Base(inputPath), filepath.Ext(inputPath)))
	if stem == "" {
		stem = "image"
	}

	return stem + eraseOutputSuffix
}

func erasePlanMessage(count int) string {
	if count == 1 {
		return "Ready to erase 1 region in 1 image."
	}

	return fmt.Sprintf("Ready to erase %d regions in 1 image.", count)
}

func eraseSuccessItem(item preparedErase, outcome EraseOutcome) models.JobResultItem {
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
		Message:     eraseResultMessage(outcome),
	}
}

func eraseResultMessage(outcome EraseOutcome) string {
	label := "regions"
	if outcome.Regions == 1 {
		label = "region"
	}

	return fmt.Sprintf("erased %d %s, %d×%d", outcome.Regions, label, outcome.Width, outcome.Height)
}

// eraseEngineJobError maps a typed engine failure to a canonical job error.
func eraseEngineJobError(eraseErr *EraseError, extraDetails map[string]any) *models.JobError {
	details := make(map[string]any, len(extraDetails)+2)
	for key, value := range extraDetails {
		details[key] = value
	}
	for key, value := range eraseErr.Details {
		details[key] = value
	}
	if eraseErr.Cause != nil {
		details["error"] = eraseErr.Cause.Error()
	}

	switch eraseErr.Code {
	case EraseCodeRuntimeUnavailable, EraseCodeModelUnavailable:
		return models.NewJobError(models.ErrorCodeRuntimeDepMissing, eraseErr.Code, eraseErr.Message, details)
	case EraseCodeInputUnsupported:
		return models.NewJobError(models.ErrorCodeUnsupportedFormat, eraseErr.Code, eraseErr.Message, details)
	case EraseCodeCancelled:
		return models.NewJobError(models.ErrorCodeCancelledByUser, eraseErr.Code, eraseErr.Message, details)
	case EraseCodeInvalidInput,
		EraseCodeInputNotFound,
		EraseCodeInputTooLarge,
		EraseCodeInvalidOption,
		EraseCodeRegionsInvalid,
		EraseCodeOutputInvalid,
		EraseCodeOutputExists:
		return models.NewJobError(models.ErrorCodeValidationInvalidInput, eraseErr.Code, eraseErr.Message, details)
	default:
		return models.NewJobError(models.ErrorCodeExecIOTransient, eraseErr.Code, eraseErr.Message, details)
	}
}

func eraseFailureJobError(failure EraseItemFailure, inputPath, outputPath string, extraDetails map[string]any) *models.JobError {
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

	return eraseEngineJobError(&EraseError{
		Code:    failure.Code,
		Message: failure.Message,
	}, details)
}

// eraseExecutionError maps a failed execution to a job error. Cancellation
// wins over the generic code, including the last item.
func eraseExecutionError(ctx context.Context, detailCode string, item preparedErase, execErr error) *models.JobError {
	if eraseIsCancellation(execErr) {
		return eraseCancelledJobError(ctx, execErr)
	}

	var eraseErr *EraseError
	if errors.As(execErr, &eraseErr) {
		if len(eraseErr.Failures) == 1 {
			return eraseFailureJobError(eraseErr.Failures[0], item.inputPath, item.outputPath, eraseErr.Details)
		}

		return eraseEngineJobError(eraseErr, map[string]any{
			"inputPath":  item.inputPath,
			"outputPath": item.outputPath,
		})
	}

	details := map[string]any{"inputPath": item.inputPath, "outputPath": item.outputPath}
	if execErr != nil {
		details["error"] = execErr.Error()
	}

	return models.NewCanonicalJobError(detailCode, "Could not erase objects in the image.", details)
}

// eraseIsCancellation classifies only an error returned by the engine. A nil
// error is a successful run even when ctx was cancelled late.
func eraseIsCancellation(execErr error) bool {
	if execErr == nil {
		return false
	}

	var eraseErr *EraseError
	if errors.As(execErr, &eraseErr) && eraseErr.Code == EraseCodeCancelled {
		return true
	}

	return errors.Is(execErr, context.Canceled) || errors.Is(execErr, context.DeadlineExceeded)
}

func eraseCancelledJobError(ctx context.Context, execErr error) *models.JobError {
	var cause error = context.Canceled
	if ctx != nil && ctx.Err() != nil {
		cause = ctx.Err()
	}

	var details map[string]any
	var eraseErr *EraseError
	if errors.As(execErr, &eraseErr) {
		if len(eraseErr.Details) > 0 {
			details = make(map[string]any, len(eraseErr.Details))
			for key, value := range eraseErr.Details {
				details[key] = value
			}
		}
		if cause == context.Canceled && eraseErr.Cause != nil {
			cause = eraseErr.Cause
		}
	}

	message := fmt.Errorf(OperationCancelledMsg, cause).Error()
	return models.NewCanonicalJobError(EraseCodeCancelled, message, details)
}
