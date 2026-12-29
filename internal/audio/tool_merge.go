package audio

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"fileforge-desktop/internal/audio/engine"
	"fileforge-desktop/internal/models"
	"fileforge-desktop/internal/outputplan"
	"fileforge-desktop/internal/platform/ffmpegex"
)

const (
	ToolIDAudioMerge = "tool.audio.merge"

	audioMergeSuffix = "_merged"
	audioMergeStage  = "audio.merge"
)

// MergeTool concatenates or mixes multiple audio inputs in queue order into
// one re-encoded output. It is a single-job multi-input tool, never a batch.
type MergeTool struct {
	probe    engine.RuntimeProbe
	runner   ffmpegex.CommandRunner
	encoders *engine.EncoderProbe
	filters  *engine.FilterProbe
}

func NewMergeTool() *MergeTool {
	return NewMergeToolWithDeps(nil, nil, nil, nil)
}

func NewMergeToolWithDeps(probe engine.RuntimeProbe, runner ffmpegex.CommandRunner, encoders *engine.EncoderProbe, filters *engine.FilterProbe) *MergeTool {
	return &MergeTool{probe: probe, runner: runner, encoders: encoders, filters: filters}
}

func (t *MergeTool) ID() string {
	return ToolIDAudioMerge
}

func (t *MergeTool) Capability() string {
	return ToolIDAudioMerge
}

func (t *MergeTool) Manifest() models.ToolManifest {
	return models.ToolManifest{
		ToolID:           t.ID(),
		Name:             "Audio Merge",
		Description:      "Concatenate or mix multiple audio files in order with optional fade in and fade out",
		Domain:           "audio",
		Capability:       t.Capability(),
		Version:          "1.0",
		SupportsSingle:   true,
		SupportsBatch:    false,
		InputExtensions:  engine.AudioInputExtensions(),
		OutputExtensions: engine.SupportedFormatNames(),
		RuntimeDeps:      []string{"ffmpeg", "ffprobe"},
		ResourceClass:    "audio",
		MaxWorkers:       1,
		Tags:             []string{"audio", "merge", "concat", "mix", "ffmpeg"},
	}
}

func (t *MergeTool) RuntimeState(ctx context.Context) models.ToolRuntimeState {
	return audioRuntimeState(ctx, t.probe, t.encoders)
}

func (t *MergeTool) Validate(ctx context.Context, req models.JobRequest) *models.JobError {
	_, planErr := t.Plan(ctx, req)

	return planErr
}

func (t *MergeTool) Plan(ctx context.Context, req models.JobRequest) (models.PlanJobResponse, *models.JobError) {
	plan := models.PlanJobResponse{Outputs: []models.PlannedOutput{}}

	if err := resolveRuntimeProbe(t.probe).Check(ctx); err != nil {
		return planFailure(plan, mapAudioError(err))
	}

	if strings.TrimSpace(req.Mode) != "single" {
		return planFailure(plan, &models.JobError{Code: engine.ErrorCodeValidation, Message: "mode must be single"})
	}

	options, optionsErr := engine.ResolveMergeOptions(req.Options)
	if optionsErr != nil {
		return planFailure(plan, &models.JobError{Code: optionsErr.Code, Message: optionsErr.Message})
	}

	if len(req.InputPaths) < engine.MinMergeInputs {
		return planFailure(plan, &models.JobError{
			Code:    engine.ErrorCodeMergeInputRequired,
			Message: fmt.Sprintf("at least %d input audio files are required", engine.MinMergeInputs),
		})
	}
	if len(req.InputPaths) > engine.MaxMergeInputs {
		return planFailure(plan, &models.JobError{
			Code:    engine.ErrorCodeMergeInputLimit,
			Message: fmt.Sprintf("one merge supports at most %d input files", engine.MaxMergeInputs),
		})
	}

	inputs := make([]string, 0, len(req.InputPaths))
	for _, rawInputPath := range req.InputPaths {
		inputPath := strings.TrimSpace(rawInputPath)
		if inputPath == "" {
			return planFailure(plan, &models.JobError{Code: engine.ErrorCodeMergeInputRequired, Message: "inputPaths must not contain empty values"})
		}
		if !engine.IsAudioInputExtension(engine.ExtensionOf(inputPath)) {
			return planFailure(plan, &models.JobError{
				Code:    engine.ErrorCodeMergeInputUnsupported,
				Message: fmt.Sprintf("merge does not support .%s input; use audio files", engine.ExtensionOf(inputPath)),
			})
		}
		if _, statErr := os.Stat(inputPath); statErr != nil {
			return planFailure(plan, &models.JobError{
				Code:    engine.ErrorCodeInputNotFound,
				Message: fmt.Sprintf("input does not exist: %s", inputPath),
				Details: map[string]any{"cause": statErr.Error()},
			})
		}
		inputs = append(inputs, inputPath)
	}

	format := engine.TargetFormatForInput(inputs[0])
	if encoderErr := checkToolEncoder(ctx, t.probe, t.encoders, format, engine.ErrorCodeMergeEncoderUnavailable); encoderErr != nil {
		return planFailure(plan, encoderErr)
	}
	if filterErr := checkToolFilters(ctx, t.filters, engine.MergeRequiredFilters(options), engine.ErrorCodeMergeFilterUnavailable); filterErr != nil {
		return planFailure(plan, filterErr)
	}

	durations := make([]float64, 0, len(inputs))
	for _, inputPath := range inputs {
		duration, ok := probeAudioSourceDuration(ctx, inputPath)
		if !ok || duration <= 0 {
			return planFailure(plan, &models.JobError{
				Code:    engine.ErrorCodeMergeDurationUnavailable,
				Message: fmt.Sprintf("the duration of %s could not be read", filepath.Base(inputPath)),
			})
		}
		durations = append(durations, duration)
	}
	expectedDuration := engine.MergeExpectedDuration(options.Mode, durations)
	if expectedDuration > engine.MaxAudioDurationSeconds {
		return planFailure(plan, &models.JobError{
			Code:    engine.ErrorCodeMergeDurationLimit,
			Message: fmt.Sprintf("the merged output would be %.1f hours long; merge is capped at %d hours", expectedDuration/3600, engine.MaxAudioDurationSeconds/3600),
		})
	}
	if options.FadeInSeconds+options.FadeOutSeconds > expectedDuration {
		return planFailure(plan, &models.JobError{
			Code:    engine.ErrorCodeMergeOptionInvalid,
			Message: fmt.Sprintf("fade in plus fade out (%.2fs) cannot exceed the %.2fs output", options.FadeInSeconds+options.FadeOutSeconds, expectedDuration),
		})
	}

	baseDir := strings.TrimSpace(req.OutputDir)
	if baseDir == "" {
		baseDir = filepath.Dir(inputs[0])
	}
	baseDir = filepath.Clean(baseDir)
	stem := audioStem(inputs[0])
	used := reserveInputPaths(inputs)
	outputPath, adjusted := outputplan.UniqueFilePath(baseDir, stem+audioMergeSuffix, format.Name, used)
	planned := models.PlannedOutput{
		InputPath:   strings.Join(inputs, ","),
		OutputPath:  outputPath,
		OutputKind:  audioOutputKindFile,
		OutputCount: 1,
	}
	if adjusted {
		planned.Adjusted = true
		planned.Warnings = append(planned.Warnings, fmt.Sprintf("%s%s.%s already exists. Saving as %s.", stem, audioMergeSuffix, format.Name, filepath.Base(outputPath)))
	}

	mergeReq := engine.MergeRequest{
		InputPaths:     inputs,
		OutputPath:     planned.OutputPath,
		Format:         format.Name,
		Options:        options,
		InputDurations: durations,
	}
	if validationErr := engine.ValidateMergeRequest(mergeReq); validationErr != nil {
		plan.Outputs = []models.PlannedOutput{planned}
		return planFailure(plan, mapAudioError(validationErr))
	}

	plan.Success = true
	plan.Message = fmt.Sprintf("Ready to merge %d audio files (%s).", len(inputs), options.Mode)
	plan.Outputs = []models.PlannedOutput{planned}
	plan.Warnings = append(plan.Warnings, planned.Warnings...)
	plan.EffectiveOptions = map[string]any{
		"mode":                    options.Mode,
		"fadeInSeconds":           options.FadeInSeconds,
		"fadeOutSeconds":          options.FadeOutSeconds,
		"outputFormat":            format.Name,
		"inputCount":              len(inputs),
		"inputDurations":          durations,
		"expectedDurationSeconds": expectedDuration,
		"mixNormalize":            false,
	}

	return plan, nil
}

func audioStem(inputPath string) string {
	stem := strings.TrimSpace(strings.TrimSuffix(filepath.Base(inputPath), filepath.Ext(inputPath)))
	if stem == "" {
		return "audio"
	}

	return stem
}

func (t *MergeTool) ExecuteSingle(ctx context.Context, req models.JobRequest) (models.JobResultItem, *models.JobError) {
	return t.ExecuteSingleWithProgress(ctx, req, nil)
}

func (t *MergeTool) ExecuteSingleWithProgress(ctx context.Context, req models.JobRequest, onProgress func(models.JobProgress)) (models.JobResultItem, *models.JobError) {
	plan, planErr := t.Plan(ctx, req)
	if planErr != nil {
		return audioPlanFailureItem(firstInputPath(req.InputPaths), firstPlannedOutputPath(plan), planErr), planErr
	}

	items, execErr := t.ExecutePlan(ctx, req, plan, onProgress)
	if len(items) > 0 {
		return items[0], execErr
	}

	jobErr := execErr
	if jobErr == nil {
		jobErr = &models.JobError{Code: engine.ErrorCodeMergeFailed, Message: "audio merge execution returned no result"}
	}

	return audioPlanFailureItem(firstInputPath(req.InputPaths), firstPlannedOutputPath(plan), jobErr), jobErr
}

func (t *MergeTool) ExecutePlan(ctx context.Context, req models.JobRequest, plan models.PlanJobResponse, onProgress func(models.JobProgress)) ([]models.JobResultItem, *models.JobError) {
	if len(plan.Outputs) == 0 {
		jobErr := &models.JobError{Code: engine.ErrorCodeMergeFailed, Message: "audio merge plan has no output"}
		return nil, jobErr
	}
	planned := plan.Outputs[0]

	options, optionsErr := mergeOptionsFromPlan(plan)
	if optionsErr != nil {
		return nil, mapAudioError(optionsErr)
	}
	format, formatOK := engine.FormatForExtension(engine.ExtensionOf(planned.OutputPath))
	if !formatOK {
		jobErr := &models.JobError{
			Code:    engine.ErrorCodeFormatUnsupported,
			Message: fmt.Sprintf("unsupported output format .%s", engine.ExtensionOf(planned.OutputPath)),
		}
		return []models.JobResultItem{audioPlanFailureItem(firstInputPath(req.InputPaths), planned.OutputPath, jobErr)}, jobErr
	}

	inputs := trimAudioPaths(req.InputPaths)
	mergeReq := engine.MergeRequest{
		InputPaths:     inputs,
		OutputPath:     planned.OutputPath,
		Format:         format.Name,
		Options:        options,
		InputDurations: planMergeDurations(plan),
	}

	var mergeProgress func(percent float64, message string)
	if onProgress != nil {
		mergeProgress = func(percent float64, _ string) {
			current := jobProgressPercent(percent)
			onProgress(models.JobProgress{
				Current: current,
				Total:   jobProgressTotal,
				Stage:   audioMergeStage,
				Message: fmt.Sprintf("Merging audio… %d%%", current),
			})
		}
	}

	mergeErr := engine.Merge(ctx, t.probe, t.filters, t.runner, mergeReq, mergeProgress)
	if mergeErr != nil {
		jobErr := mapAudioError(mergeErr)
		return []models.JobResultItem{audioPlanFailureItem(firstInputPath(inputs), planned.OutputPath, jobErr)}, jobErr
	}

	item := models.JobResultItem{
		InputPath:   firstInputPath(inputs),
		OutputPath:  planned.OutputPath,
		Outputs:     []string{planned.OutputPath},
		OutputCount: 1,
		Success:     true,
		Message:     "Audio merge successful.",
		Details: map[string]any{
			"mode":            options.Mode,
			"outputFormat":    format.Name,
			"inputCount":      len(inputs),
			"fadeInSeconds":   options.FadeInSeconds,
			"fadeOutSeconds":  options.FadeOutSeconds,
			"normalizeMixing": false,
		},
	}
	if expected, ok := numericAny(plan.EffectiveOptions["expectedDurationSeconds"]); ok {
		item.Details["expectedDurationSeconds"] = expected
	}

	return []models.JobResultItem{item}, nil
}

func mergeOptionsFromPlan(plan models.PlanJobResponse) (engine.MergeOptions, *engine.AudioError) {
	raw := map[string]any{
		"mode": optionString(plan.EffectiveOptions, "mode"),
	}
	if value, ok := plan.EffectiveOptions["fadeInSeconds"]; ok {
		raw["fadeInSeconds"] = value
	}
	if value, ok := plan.EffectiveOptions["fadeOutSeconds"]; ok {
		raw["fadeOutSeconds"] = value
	}

	return engine.ResolveMergeOptions(raw)
}

func planMergeDurations(plan models.PlanJobResponse) []float64 {
	switch typed := plan.EffectiveOptions["inputDurations"].(type) {
	case []float64:
		return append([]float64(nil), typed...)
	case []any:
		durations := make([]float64, 0, len(typed))
		for _, raw := range typed {
			if value, ok := numericAny(raw); ok {
				durations = append(durations, value)
			}
		}
		return durations
	default:
		return nil
	}
}

func trimAudioPaths(inputPaths []string) []string {
	trimmed := make([]string, 0, len(inputPaths))
	for _, inputPath := range inputPaths {
		trimmed = append(trimmed, strings.TrimSpace(inputPath))
	}

	return trimmed
}
