package audio

import (
	"context"
	"fmt"
	"path/filepath"
	"strings"

	"fileforge-desktop/internal/audio/engine"
	"fileforge-desktop/internal/models"
	"fileforge-desktop/internal/platform/ffmpegex"
)

const (
	ToolIDAudioCleanup = "tool.audio.cleanup"

	audioCleanupSuffix = "_cleaned"
	audioCleanupStage  = "audio.cleanup"
)

// CleanupTool cleans audio noise and voice tone with an ffmpeg filter chain.
// The input container is preserved (OGG becomes Opus and AAC becomes M4A, as
// in normalize), and the input file is never modified.
type CleanupTool struct {
	probe    engine.RuntimeProbe
	runner   ffmpegex.CommandRunner
	encoders *engine.EncoderProbe
	filters  *engine.FilterProbe
}

func NewCleanupTool() *CleanupTool {
	return NewCleanupToolWithDeps(nil, nil, nil, nil)
}

func NewCleanupToolWithDeps(probe engine.RuntimeProbe, runner ffmpegex.CommandRunner, encoders *engine.EncoderProbe, filters *engine.FilterProbe) *CleanupTool {
	return &CleanupTool{probe: probe, runner: runner, encoders: encoders, filters: filters}
}

func (t *CleanupTool) ID() string {
	return ToolIDAudioCleanup
}

func (t *CleanupTool) Capability() string {
	return ToolIDAudioCleanup
}

func (t *CleanupTool) Manifest() models.ToolManifest {
	return models.ToolManifest{
		ToolID:           t.ID(),
		Name:             "Audio Cleanup",
		Description:      "Denoise and clean audio with adaptive denoising, hum removal, noise gate, declick and voice presets",
		Domain:           "audio",
		Capability:       t.Capability(),
		Version:          "1.0",
		SupportsSingle:   true,
		SupportsBatch:    true,
		InputExtensions:  engine.AudioInputExtensions(),
		OutputExtensions: engine.SupportedFormatNames(),
		RuntimeDeps:      []string{"ffmpeg", "ffprobe"},
		ResourceClass:    "audio",
		MaxWorkers:       1,
		Tags:             []string{"audio", "cleanup", "denoise", "ffmpeg"},
	}
}

func (t *CleanupTool) RuntimeState(ctx context.Context) models.ToolRuntimeState {
	return audioRuntimeState(ctx, t.probe, t.encoders)
}

func (t *CleanupTool) Validate(ctx context.Context, req models.JobRequest) *models.JobError {
	_, planErr := t.Plan(ctx, req)

	return planErr
}

func (t *CleanupTool) Plan(ctx context.Context, req models.JobRequest) (models.PlanJobResponse, *models.JobError) {
	plan := models.PlanJobResponse{Outputs: []models.PlannedOutput{}}

	if err := resolveRuntimeProbe(t.probe).Check(ctx); err != nil {
		return planFailure(plan, mapAudioError(err))
	}

	if rawFormat, supplied := optionNumberString(req.Options, "format"); supplied && rawFormat != "" {
		return planFailure(plan, &models.JobError{
			Code:    engine.ErrorCodeCleanupOptionInvalid,
			Message: "cleanup preserves the input container and does not accept a format option",
		})
	}

	switch strings.TrimSpace(req.Mode) {
	case "single":
		if len(req.InputPaths) != 1 {
			return planFailure(plan, &models.JobError{Code: engine.ErrorCodeValidation, Message: "exactly 1 input file is required"})
		}
	case "batch":
		if len(req.InputPaths) < 1 {
			return planFailure(plan, &models.JobError{Code: engine.ErrorCodeValidation, Message: "at least 1 input file is required"})
		}
	default:
		return planFailure(plan, &models.JobError{Code: engine.ErrorCodeValidation, Message: "mode must be single or batch"})
	}

	options, optionsErr := engine.ResolveCleanupOptions(req.Options)
	if optionsErr != nil {
		return planFailure(plan, &models.JobError{Code: optionsErr.Code, Message: optionsErr.Message})
	}

	requiredFilters := engine.CleanupRequiredFilters(options)
	if filterErr := checkToolFilters(ctx, t.filters, requiredFilters, engine.ErrorCodeCleanupFilterUnavailable); filterErr != nil {
		return planFailure(plan, filterErr)
	}

	used := reserveInputPaths(req.InputPaths)
	outputs := make([]models.PlannedOutput, 0, len(req.InputPaths))
	warnings := make([]string, 0)
	checkedEncoders := make(map[string]struct{})

	for _, rawInputPath := range req.InputPaths {
		inputPath := strings.TrimSpace(rawInputPath)
		if inputPath == "" {
			return planFailure(plan, &models.JobError{Code: engine.ErrorCodeValidation, Message: "inputPaths must not contain empty values"})
		}
		if !engine.IsAudioInputExtension(engine.ExtensionOf(inputPath)) {
			return planFailure(plan, &models.JobError{
				Code:    engine.ErrorCodeCleanupInputUnsupported,
				Message: fmt.Sprintf("cleanup does not support .%s input; use an audio file", engine.ExtensionOf(inputPath)),
			})
		}

		format := engine.TargetFormatForInput(inputPath)
		if _, checked := checkedEncoders[format.Encoder]; !checked {
			if encoderErr := checkToolEncoder(ctx, t.probe, t.encoders, format, engine.ErrorCodeCleanupEncoderUnavailable); encoderErr != nil {
				plan.Outputs = outputs
				return planFailure(plan, encoderErr)
			}
			checkedEncoders[format.Encoder] = struct{}{}
		}

		duration, ok := probeAudioSourceDuration(ctx, inputPath)
		if !ok || duration <= 0 {
			plan.Outputs = outputs
			return planFailure(plan, &models.JobError{
				Code:    engine.ErrorCodeCleanupDurationUnavailable,
				Message: fmt.Sprintf("the duration of %s could not be read", filepath.Base(inputPath)),
			})
		}
		if duration > engine.MaxAudioDurationSeconds {
			plan.Outputs = outputs
			return planFailure(plan, &models.JobError{
				Code:    engine.ErrorCodeCleanupDurationLimit,
				Message: fmt.Sprintf("%s is %.1f hours long; cleanup is capped at %d hours per file", filepath.Base(inputPath), duration/3600, engine.MaxAudioDurationSeconds/3600),
			})
		}

		planned := planAutoAudioOutput(inputPath, req.OutputDir, audioCleanupSuffix, format.Name, used)
		outputs = append(outputs, planned)
		warnings = append(warnings, planned.Warnings...)

		if planErr := mapAudioError(engine.ValidateCleanupRequest(engine.CleanupRequest{
			InputPath:  planned.InputPath,
			OutputPath: planned.OutputPath,
			Format:     format.Name,
			Options:    options,
		})); planErr != nil {
			plan.Outputs = outputs
			return planFailure(plan, planErr)
		}
	}

	plan.Success = true
	plan.Message = fmt.Sprintf("Ready to clean %d %s.", len(outputs), pluralize("file", len(outputs)))
	plan.Outputs = outputs
	plan.Warnings = warnings
	effective := map[string]any{
		"format":          "preserve",
		"preset":          options.Preset,
		"requiredFilters": requiredFilters,
	}
	if options.Preset == engine.CleanupPresetCustom {
		effective["denoise"] = options.Denoise
		if options.Denoise {
			effective["denoiseStrength"] = options.DenoiseStrength
		}
		effective["humFrequency"] = options.HumFrequency
		effective["noiseGate"] = options.NoiseGate
		effective["declick"] = options.Declick
	}
	plan.EffectiveOptions = effective

	return plan, nil
}

func (t *CleanupTool) ExecuteSingle(ctx context.Context, req models.JobRequest) (models.JobResultItem, *models.JobError) {
	return t.ExecuteSingleWithProgress(ctx, req, nil)
}

func (t *CleanupTool) ExecuteSingleWithProgress(ctx context.Context, req models.JobRequest, onProgress func(models.JobProgress)) (models.JobResultItem, *models.JobError) {
	return executeSingleWithPlan(ctx, req, t.Plan, t.ExecutePlan, onProgress)
}

func (t *CleanupTool) ExecuteBatch(ctx context.Context, req models.JobRequest, onProgress func(models.JobProgress)) ([]models.JobResultItem, *models.JobError) {
	plan, planErr := t.Plan(ctx, req)
	if planErr != nil {
		return nil, planErr
	}

	return t.ExecutePlan(ctx, req, plan, onProgress)
}

func (t *CleanupTool) ExecutePlan(ctx context.Context, req models.JobRequest, plan models.PlanJobResponse, onProgress func(models.JobProgress)) ([]models.JobResultItem, *models.JobError) {
	options, optionsErr := cleanupOptionsFromPlan(plan)
	if optionsErr != nil {
		return nil, mapAudioError(optionsErr)
	}

	return executeAudioPlan(ctx, plan, onProgress, audioCleanupStage, func(ctx context.Context, planned models.PlannedOutput, itemProgress func(float64, string)) (models.JobResultItem, *models.JobError) {
		format, ok := engine.FormatForExtension(engine.ExtensionOf(planned.OutputPath))
		if !ok {
			return models.JobResultItem{}, &models.JobError{
				Code:    engine.ErrorCodeFormatUnsupported,
				Message: fmt.Sprintf("unsupported output format .%s", engine.ExtensionOf(planned.OutputPath)),
			}
		}

		cleanErr := engine.Cleanup(ctx, t.probe, t.filters, t.runner, engine.CleanupRequest{
			InputPath:  planned.InputPath,
			OutputPath: planned.OutputPath,
			Format:     format.Name,
			Options:    options,
		}, itemProgress)
		if cleanErr != nil {
			return models.JobResultItem{}, mapAudioError(cleanErr)
		}

		item := successItem(planned, "Audio cleanup successful.")
		item.Details = map[string]any{
			"format":  format.Name,
			"preset":  options.Preset,
			"filters": engine.CleanupRequiredFilters(options),
		}

		return item, nil
	})
}

func cleanupOptionsFromPlan(plan models.PlanJobResponse) (engine.CleanupOptions, *engine.AudioError) {
	raw := map[string]any{"preset": optionString(plan.EffectiveOptions, "preset")}
	if raw["preset"] == engine.CleanupPresetCustom {
		for _, key := range []string{"denoise", "denoiseStrength", "humFrequency", "noiseGate", "declick"} {
			if value, ok := plan.EffectiveOptions[key]; ok {
				raw[key] = value
			}
		}
	}

	return engine.ResolveCleanupOptions(raw)
}
