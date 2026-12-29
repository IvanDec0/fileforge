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
	ToolIDAudioTrimSilence = "tool.audio.trim_silence"

	audioTrimSilenceSuffix = "_trimmed"
	audioTrimSilenceStage  = "audio.trim_silence"
)

// detectAudioTrimPlan is a package variable so plan tests can describe
// detected silences without running ffmpeg.
var detectAudioTrimPlan = engine.DetectTrimPlan

// TrimSilenceTool removes silent gaps and leading/trailing dead air while
// keeping padding around speech. The input file is never modified.
type TrimSilenceTool struct {
	probe    engine.RuntimeProbe
	runner   ffmpegex.CommandRunner
	encoders *engine.EncoderProbe
	filters  *engine.FilterProbe
}

func NewTrimSilenceTool() *TrimSilenceTool {
	return NewTrimSilenceToolWithDeps(nil, nil, nil, nil)
}

func NewTrimSilenceToolWithDeps(probe engine.RuntimeProbe, runner ffmpegex.CommandRunner, encoders *engine.EncoderProbe, filters *engine.FilterProbe) *TrimSilenceTool {
	return &TrimSilenceTool{probe: probe, runner: runner, encoders: encoders, filters: filters}
}

func (t *TrimSilenceTool) ID() string {
	return ToolIDAudioTrimSilence
}

func (t *TrimSilenceTool) Capability() string {
	return ToolIDAudioTrimSilence
}

func (t *TrimSilenceTool) Manifest() models.ToolManifest {
	return models.ToolManifest{
		ToolID:           t.ID(),
		Name:             "Trim Silence",
		Description:      "Remove silent gaps, leading and trailing dead air while keeping padding around speech",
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
		Tags:             []string{"audio", "silence", "trim", "ffmpeg"},
	}
}

func (t *TrimSilenceTool) RuntimeState(ctx context.Context) models.ToolRuntimeState {
	return audioRuntimeState(ctx, t.probe, t.encoders)
}

func (t *TrimSilenceTool) Validate(ctx context.Context, req models.JobRequest) *models.JobError {
	_, planErr := t.Plan(ctx, req)

	return planErr
}

func (t *TrimSilenceTool) Plan(ctx context.Context, req models.JobRequest) (models.PlanJobResponse, *models.JobError) {
	plan := models.PlanJobResponse{Outputs: []models.PlannedOutput{}}

	if err := resolveRuntimeProbe(t.probe).Check(ctx); err != nil {
		return planFailure(plan, mapAudioError(err))
	}

	if rawFormat, supplied := optionNumberString(req.Options, "format"); supplied && rawFormat != "" {
		return planFailure(plan, &models.JobError{
			Code:    engine.ErrorCodeTrimSilenceOptionInvalid,
			Message: "trim silence preserves the input container and does not accept a format option",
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

	options, optionsErr := engine.ResolveTrimSilenceOptions(req.Options)
	if optionsErr != nil {
		return planFailure(plan, &models.JobError{Code: optionsErr.Code, Message: optionsErr.Message})
	}

	used := reserveInputPaths(req.InputPaths)
	outputs := make([]models.PlannedOutput, 0, len(req.InputPaths))
	warnings := make([]string, 0)
	trimPlans := make([]map[string]any, 0, len(req.InputPaths))
	checkedEncoders := make(map[string]struct{})
	checkedFilters := make(map[string]struct{})

	for _, rawInputPath := range req.InputPaths {
		inputPath := strings.TrimSpace(rawInputPath)
		if inputPath == "" {
			return planFailure(plan, &models.JobError{Code: engine.ErrorCodeValidation, Message: "inputPaths must not contain empty values"})
		}
		if !engine.IsAudioInputExtension(engine.ExtensionOf(inputPath)) {
			return planFailure(plan, &models.JobError{
				Code:    engine.ErrorCodeTrimSilenceInputUnsupported,
				Message: fmt.Sprintf("silence trimming does not support .%s input; use an audio file", engine.ExtensionOf(inputPath)),
			})
		}

		format := engine.TargetFormatForInput(inputPath)
		if _, checked := checkedEncoders[format.Encoder]; !checked {
			if encoderErr := checkToolEncoder(ctx, t.probe, t.encoders, format, engine.ErrorCodeTrimSilenceEncoderUnavailable); encoderErr != nil {
				plan.Outputs = outputs
				return planFailure(plan, encoderErr)
			}
			checkedEncoders[format.Encoder] = struct{}{}
		}

		duration, ok := probeAudioSourceDuration(ctx, inputPath)
		if !ok || duration <= 0 {
			plan.Outputs = outputs
			return planFailure(plan, &models.JobError{
				Code:    engine.ErrorCodeTrimSilenceDurationUnavailable,
				Message: fmt.Sprintf("the duration of %s could not be read", filepath.Base(inputPath)),
			})
		}
		if duration > engine.MaxAudioDurationSeconds {
			plan.Outputs = outputs
			return planFailure(plan, &models.JobError{
				Code:    engine.ErrorCodeTrimSilenceDurationLimit,
				Message: fmt.Sprintf("%s is %.1f hours long; silence trimming is capped at %d hours per file", filepath.Base(inputPath), duration/3600, engine.MaxAudioDurationSeconds/3600),
			})
		}

		trimPlan, detectErr := detectAudioTrimPlan(ctx, inputPath, duration, options)
		if detectErr != nil {
			plan.Outputs = outputs
			return planFailure(plan, mapAudioError(detectErr))
		}

		requiredFilters := engine.TrimSilenceRequiredFilters(trimPlan.Segments)
		filterKey := strings.Join(requiredFilters, ",")
		if _, checked := checkedFilters[filterKey]; !checked {
			if filterErr := checkToolFilters(ctx, t.filters, requiredFilters, engine.ErrorCodeTrimSilenceFilterUnavailable); filterErr != nil {
				plan.Outputs = outputs
				return planFailure(plan, filterErr)
			}
			checkedFilters[filterKey] = struct{}{}
		}

		planned := planAutoAudioOutput(inputPath, req.OutputDir, audioTrimSilenceSuffix, format.Name, used)
		outputs = append(outputs, planned)
		warnings = append(warnings, planned.Warnings...)

		if planErr := mapAudioError(engine.ValidateTrimSilenceRequest(engine.TrimSilenceRequest{
			InputPath:  planned.InputPath,
			OutputPath: planned.OutputPath,
			Format:     format.Name,
			Segments:   trimPlan.Segments,
		})); planErr != nil {
			plan.Outputs = outputs
			return planFailure(plan, planErr)
		}

		if !trimPlan.Trimmed {
			warnings = append(warnings, fmt.Sprintf("no_silence_removed: %s has no removable silence; it will be re-encoded unchanged.", filepath.Base(inputPath)))
		}

		trimPlans = append(trimPlans, map[string]any{
			"input":          inputPath,
			"output":         planned.OutputPath,
			"trimmed":        trimPlan.Trimmed,
			"keptSeconds":    trimPlan.KeptSeconds,
			"removedSeconds": trimPlan.RemovedSeconds,
			"segments":       trimSegmentsToMaps(trimPlan.Segments),
		})
	}

	plan.Success = true
	plan.Message = fmt.Sprintf("Ready to trim silence from %d %s.", len(outputs), pluralize("file", len(outputs)))
	plan.Outputs = outputs
	plan.Warnings = warnings
	plan.EffectiveOptions = map[string]any{
		"format":            "preserve",
		"thresholdDb":       options.ThresholdDb,
		"minSilenceSeconds": options.MinSilenceSeconds,
		"paddingSeconds":    options.PaddingSeconds,
		"fileCount":         len(outputs),
		"trimPlans":         trimPlans,
	}

	return plan, nil
}

func trimSegmentsToMaps(segments []engine.TrimSegment) []map[string]any {
	items := make([]map[string]any, 0, len(segments))
	for _, segment := range segments {
		items = append(items, map[string]any{
			"start": segment.StartSeconds,
			"end":   segment.EndSeconds,
		})
	}

	return items
}

func (t *TrimSilenceTool) ExecuteSingle(ctx context.Context, req models.JobRequest) (models.JobResultItem, *models.JobError) {
	return t.ExecuteSingleWithProgress(ctx, req, nil)
}

func (t *TrimSilenceTool) ExecuteSingleWithProgress(ctx context.Context, req models.JobRequest, onProgress func(models.JobProgress)) (models.JobResultItem, *models.JobError) {
	return executeSingleWithPlan(ctx, req, t.Plan, t.ExecutePlan, onProgress)
}

func (t *TrimSilenceTool) ExecuteBatch(ctx context.Context, req models.JobRequest, onProgress func(models.JobProgress)) ([]models.JobResultItem, *models.JobError) {
	plan, planErr := t.Plan(ctx, req)
	if planErr != nil {
		return nil, planErr
	}

	return t.ExecutePlan(ctx, req, plan, onProgress)
}

type plannedTrimEntry struct {
	segments       []engine.TrimSegment
	trimmed        bool
	keptSeconds    float64
	removedSeconds float64
}

func (t *TrimSilenceTool) ExecutePlan(ctx context.Context, req models.JobRequest, plan models.PlanJobResponse, onProgress func(models.JobProgress)) ([]models.JobResultItem, *models.JobError) {
	entries := trimEntriesByInput(plan)
	if len(entries) == 0 && len(plan.Outputs) > 0 {
		return nil, mapAudioError(&engine.AudioError{
			Code:    engine.ErrorCodeTrimSilenceOptionInvalid,
			Message: "the silence trim plan is missing its kept segments",
		})
	}

	return executeAudioPlan(ctx, plan, onProgress, audioTrimSilenceStage, func(ctx context.Context, planned models.PlannedOutput, itemProgress func(float64, string)) (models.JobResultItem, *models.JobError) {
		entry, ok := entries[planned.InputPath]
		if !ok {
			return models.JobResultItem{}, mapAudioError(&engine.AudioError{
				Code:    engine.ErrorCodeTrimSilenceOptionInvalid,
				Message: "the silence trim plan is missing this input",
			})
		}
		format, formatOK := engine.FormatForExtension(engine.ExtensionOf(planned.OutputPath))
		if !formatOK {
			return models.JobResultItem{}, &models.JobError{
				Code:    engine.ErrorCodeFormatUnsupported,
				Message: fmt.Sprintf("unsupported output format .%s", engine.ExtensionOf(planned.OutputPath)),
			}
		}

		trimErr := engine.TrimSilence(ctx, t.probe, t.filters, t.runner, engine.TrimSilenceRequest{
			InputPath:  planned.InputPath,
			OutputPath: planned.OutputPath,
			Format:     format.Name,
			Segments:   entry.segments,
		}, itemProgress)
		if trimErr != nil {
			return models.JobResultItem{}, mapAudioError(trimErr)
		}

		message := fmt.Sprintf("Silence trimmed: removed %.1fs.", entry.removedSeconds)
		if !entry.trimmed {
			message = "No silence removed; audio re-encoded unchanged."
		}
		item := successItem(planned, message)
		item.Details = map[string]any{
			"format":           format.Name,
			"trimmed":          entry.trimmed,
			"noSilenceRemoved": !entry.trimmed,
			"segmentCount":     len(entry.segments),
			"keptSeconds":      entry.keptSeconds,
			"removedSeconds":   entry.removedSeconds,
		}

		return item, nil
	})
}

func trimEntriesByInput(plan models.PlanJobResponse) map[string]plannedTrimEntry {
	entries := make(map[string]plannedTrimEntry)
	rawPlans := plan.EffectiveOptions["trimPlans"]
	var items []map[string]any
	switch typed := rawPlans.(type) {
	case []map[string]any:
		items = typed
	case []any:
		for _, raw := range typed {
			if item, ok := raw.(map[string]any); ok {
				items = append(items, item)
			}
		}
	}

	for _, item := range items {
		input, _ := item["input"].(string)
		if strings.TrimSpace(input) == "" {
			continue
		}
		segments := trimSegmentsFromAny(item["segments"])
		if len(segments) == 0 {
			continue
		}
		trimmed, _ := item["trimmed"].(bool)
		kept, _ := numericAny(item["keptSeconds"])
		removed, _ := numericAny(item["removedSeconds"])
		entries[input] = plannedTrimEntry{
			segments:       segments,
			trimmed:        trimmed,
			keptSeconds:    kept,
			removedSeconds: removed,
		}
	}

	return entries
}

func trimSegmentsFromAny(raw any) []engine.TrimSegment {
	var items []map[string]any
	switch typed := raw.(type) {
	case []map[string]any:
		items = typed
	case []any:
		for _, entry := range typed {
			if item, ok := entry.(map[string]any); ok {
				items = append(items, item)
			}
		}
	}

	segments := make([]engine.TrimSegment, 0, len(items))
	for _, item := range items {
		start, startOK := numericAny(item["start"])
		end, endOK := numericAny(item["end"])
		if !startOK || !endOK {
			continue
		}
		segments = append(segments, engine.TrimSegment{StartSeconds: start, EndSeconds: end})
	}

	return segments
}

func numericAny(raw any) (float64, bool) {
	switch typed := raw.(type) {
	case float64:
		return typed, true
	case float32:
		return float64(typed), true
	case int:
		return float64(typed), true
	case int32:
		return float64(typed), true
	case int64:
		return float64(typed), true
	default:
		return 0, false
	}
}
