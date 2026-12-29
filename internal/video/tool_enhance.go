package video

import (
	"context"
	"fmt"
	"path/filepath"
	"strings"

	"fileforge-desktop/internal/inspect"
	"fileforge-desktop/internal/jobs"
	"fileforge-desktop/internal/models"
	"fileforge-desktop/internal/video/engine"
)

const (
	ToolIDVideoEnhance = "tool.video.enhance"

	videoEnhanceOutputSuffix = "_enhanced"
)

// EnhanceTool stabilizes and restores videos with ffmpeg filters. Stabilization
// runs vidstabdetect in a private workspace first and then vidstabtransform in
// the encode pass; the workspace and its transforms file are always removed.
type EnhanceTool struct {
	probe   engine.RuntimeProbe
	runner  engine.CommandRunner
	filters *engine.FilterProbe
}

func NewEnhanceTool() *EnhanceTool {
	return NewEnhanceToolWithDeps(nil, nil, nil)
}

func NewEnhanceToolWithDeps(probe engine.RuntimeProbe, runner engine.CommandRunner, filters ...*engine.FilterProbe) *EnhanceTool {
	var filterProbe *engine.FilterProbe
	if len(filters) > 0 {
		filterProbe = filters[0]
	}
	return &EnhanceTool{probe: probe, runner: runner, filters: filterProbe}
}

func (t *EnhanceTool) ID() string {
	return ToolIDVideoEnhance
}

func (t *EnhanceTool) Capability() string {
	return ToolIDVideoEnhance
}

func (t *EnhanceTool) Manifest() models.ToolManifest {
	return models.ToolManifest{
		ToolID:           t.ID(),
		Name:             "Video Enhance",
		Description:      "Stabilize, denoise and restore videos with two-pass vidstab presets and custom filters",
		Domain:           "video",
		Capability:       t.Capability(),
		Version:          "1.0",
		SupportsSingle:   true,
		SupportsBatch:    true,
		InputExtensions:  engine.EnhanceInputExtensions(),
		OutputExtensions: []string{engine.TargetFormatMP4, engine.TargetFormatWebM},
		RuntimeDeps:      []string{"ffmpeg", "ffprobe"},
		ResourceClass:    "external",
		MaxWorkers:       1,
		Tags:             []string{"video", "enhance", "stabilize", "denoise", "ffmpeg"},
	}
}

func (t *EnhanceTool) RuntimeState(ctx context.Context) models.ToolRuntimeState {
	if err := resolveRuntimeProbe(t.probe).Check(ctx); err != nil {
		return models.ToolRuntimeState{Status: "degraded", Healthy: false, Reason: err.Error()}
	}

	return models.ToolRuntimeState{Status: "enabled", Healthy: true}
}

func (t *EnhanceTool) Validate(ctx context.Context, req models.JobRequest) *models.JobError {
	_, planErr := t.Plan(ctx, req)
	return planErr
}

// Plan resolves every output path and enforces the option, input, duration and
// resolution contracts without running ffmpeg. Outputs default to
// <stem>_enhanced.<ext> and never overwrite an existing file.
func (t *EnhanceTool) Plan(ctx context.Context, req models.JobRequest) (models.PlanJobResponse, *models.JobError) {
	plan := models.PlanJobResponse{Outputs: []models.PlannedOutput{}}

	if runtimeErr := checkVideoRuntime(ctx, t.probe); runtimeErr != nil {
		return planFailure(plan, runtimeErr)
	}

	mode := strings.TrimSpace(req.Mode)
	switch mode {
	case "single":
		if len(req.InputPaths) != 1 {
			return planFailure(plan, &models.JobError{Code: engine.ErrorCodeVideoEnhanceValidation, Message: "exactly 1 input video is required"})
		}
	case "batch":
		if len(req.InputPaths) < 1 {
			return planFailure(plan, &models.JobError{Code: engine.ErrorCodeVideoEnhanceValidation, Message: "at least 1 input video is required"})
		}
	default:
		return planFailure(plan, &models.JobError{Code: engine.ErrorCodeVideoEnhanceValidation, Message: "mode must be single or batch"})
	}

	options, optionsErr := engine.ResolveEnhanceOptions(req.Options)
	if optionsErr != nil {
		return planFailure(plan, mapVideoError(optionsErr))
	}
	if filterErr := engine.EnsureEnhanceFilters(ctx, t.filters, engine.EnhanceRequiredFilters(options)); filterErr != nil {
		return planFailure(plan, mapVideoError(filterErr))
	}

	effects, effectsErr := engine.EnhanceEffectsForOptions(options)
	if effectsErr != nil {
		return planFailure(plan, mapVideoError(effectsErr))
	}

	outputDir := strings.TrimSpace(req.OutputDir)
	if outputDir == "" {
		outputDir = optionString(req.Options, "outputDir")
	}
	used := reserveInputPaths(req.InputPaths)
	outputs := make([]models.PlannedOutput, 0, len(req.InputPaths))
	warnings := make([]string, 0, len(req.InputPaths)+2)

	for _, rawInputPath := range req.InputPaths {
		inputPath := strings.TrimSpace(rawInputPath)
		if inputPath == "" {
			return planFailure(plan, &models.JobError{Code: engine.ErrorCodeVideoEnhanceValidation, Message: "inputPaths must not contain empty values"})
		}

		extension := strings.TrimPrefix(strings.ToLower(filepath.Ext(inputPath)), ".")
		if !engine.IsEnhanceInputExtension(extension) {
			return planFailure(plan, &models.JobError{
				Code:    engine.ErrorCodeVideoEnhanceInputUnsupported,
				Message: fmt.Sprintf("enhance does not support .%s input; use mp4, mov, mkv or webm", extension),
			})
		}

		metadata, metadataOK := probeVideoMetadata(ctx, inputPath)
		if !metadataOK || metadata.VideoCodec == "" || metadata.Width <= 0 || metadata.Height <= 0 {
			return planFailure(plan, &models.JobError{
				Code:    engine.ErrorCodeVideoEnhanceInputUnsupported,
				Message: "the input is not a readable video with a known frame size",
			})
		}
		if metadata.DurationSeconds <= 0 {
			return planFailure(plan, &models.JobError{
				Code:    engine.ErrorCodeVideoEnhanceDurationUnavailable,
				Message: "the video duration could not be read",
			})
		}
		if capErr := validateEnhanceCaps(inputPath, metadata); capErr != nil {
			return planFailure(plan, capErr)
		}

		format := engine.OutputFormatForInput(inputPath)
		planned := planAutoVideoOutput(inputPath, outputDir, videoEnhanceOutputSuffix, format, used)
		planErr := mapVideoError(engine.ValidateEnhanceRequest(engine.EnhanceRequest{
			InputPath:     planned.InputPath,
			OutputPath:    planned.OutputPath,
			TargetFormat:  format,
			QualityPreset: engine.EnhanceQualityPreset,
			Options:       options,
		}))

		outputs = append(outputs, planned)
		warnings = append(warnings, planned.Warnings...)
		if planErr != nil {
			plan.Outputs = outputs
			return planFailure(plan, planErr)
		}
	}

	warnings = append(warnings, "Video enhancement re-encodes every frame; stream copy is not possible.")
	if effects.Stabilize {
		warnings = append(warnings, "Stabilization runs a detection pass before encoding, so it takes roughly twice as long.")
	}

	plan.Success = true
	plan.Message = videoEnhancePlanMessage(len(outputs))
	plan.Outputs = outputs
	plan.Warnings = warnings

	effectiveOptions := map[string]any{
		"preset":        options.Preset,
		"qualityPreset": engine.EnhanceQualityPreset,
		"filters":       engine.EnhanceRequiredFilters(options),
	}
	if options.Preset == engine.EnhancePresetCustom {
		effectiveOptions["stabilize"] = options.Stabilize
		if options.Stabilize {
			effectiveOptions["shakiness"] = options.Shakiness
			effectiveOptions["smoothing"] = options.Smoothing
		}
		effectiveOptions["denoise"] = options.Denoise
		effectiveOptions["deband"] = options.Deband
		effectiveOptions["deflicker"] = options.Deflicker
		effectiveOptions["deinterlace"] = options.Deinterlace
	}
	plan.EffectiveOptions = effectiveOptions

	return plan, nil
}

func validateEnhanceCaps(inputPath string, metadata inspect.VideoMetadata) *models.JobError {
	if metadata.DurationSeconds > engine.EnhanceMaxDurationSeconds {
		return &models.JobError{
			Code: engine.ErrorCodeVideoEnhanceDurationLimit,
			Message: fmt.Sprintf(
				"%s is %.1f minutes long; enhancement is capped at %d minutes per file",
				filepath.Base(inputPath),
				metadata.DurationSeconds/60,
				engine.EnhanceMaxDurationSeconds/60,
			),
			Details: map[string]any{
				"durationSeconds":    metadata.DurationSeconds,
				"maxDurationSeconds": engine.EnhanceMaxDurationSeconds,
			},
		}
	}

	longSide, shortSide := metadata.Width, metadata.Height
	if shortSide > longSide {
		longSide, shortSide = shortSide, longSide
	}
	if longSide > engine.EnhanceMaxWidth || shortSide > engine.EnhanceMaxHeight || metadata.Width*metadata.Height > engine.EnhanceMaxPixels {
		return &models.JobError{
			Code: engine.ErrorCodeVideoEnhanceResolutionLimit,
			Message: fmt.Sprintf(
				"%s is %d×%d; enhancement supports up to 1920×1080, or 1080×1920 for portrait video",
				filepath.Base(inputPath),
				metadata.Width,
				metadata.Height,
			),
			Details: map[string]any{
				"width":  metadata.Width,
				"height": metadata.Height,
			},
		}
	}

	return nil
}

func (t *EnhanceTool) ExecuteSingle(ctx context.Context, req models.JobRequest) (models.JobResultItem, *models.JobError) {
	return t.ExecuteSingleWithProgress(ctx, req, nil)
}

func (t *EnhanceTool) ExecuteSingleWithProgress(ctx context.Context, req models.JobRequest, onProgress func(models.JobProgress)) (models.JobResultItem, *models.JobError) {
	plan, planErr := t.Plan(ctx, req)
	if planErr != nil {
		return videoPlanFailureItem(firstInputPath(req.InputPaths), firstPlannedOutputPath(plan), planErr), planErr
	}

	items, execErr := t.ExecutePlan(ctx, req, plan, onProgress)
	if len(items) > 0 {
		return items[0], execErr
	}

	jobErr := execErr
	if jobErr == nil {
		jobErr = &models.JobError{Code: "EXECUTION_ERROR", Message: "video enhance execution returned no result"}
	}

	return videoPlanFailureItem(firstInputPath(req.InputPaths), firstPlannedOutputPath(plan), jobErr), jobErr
}

func (t *EnhanceTool) ExecuteBatch(ctx context.Context, req models.JobRequest, onProgress func(models.JobProgress)) ([]models.JobResultItem, *models.JobError) {
	plan, planErr := t.Plan(ctx, req)
	if planErr != nil {
		return nil, planErr
	}

	return t.ExecutePlan(ctx, req, plan, onProgress)
}

// ExecutePlan enhances exactly the outputs resolved by Plan. Items stay
// sequential (the external class holds one slot) and failures are isolated per
// item so a batch reports partial success.
func (t *EnhanceTool) ExecutePlan(ctx context.Context, req models.JobRequest, plan models.PlanJobResponse, onProgress func(models.JobProgress)) ([]models.JobResultItem, *models.JobError) {
	items := make([]models.JobResultItem, 0, len(plan.Outputs))
	var firstErr *models.JobError
	total := len(plan.Outputs)

	for index, planned := range plan.Outputs {
		select {
		case <-ctx.Done():
			cancelErr := mapVideoError(&engine.VideoError{Code: engine.ErrorCodeVideoEnhanceCancelled, Message: "video enhancement canceled", Cause: ctx.Err()})
			return items, cancelErr
		default:
		}

		enhanceReq, requestErr := enhanceRequestFromPlan(planned, plan.EffectiveOptions)
		if requestErr != nil {
			jobErr := mapVideoError(requestErr)
			if firstErr == nil {
				firstErr = jobErr
			}
			items = append(items, videoPlanFailureItem(planned.InputPath, planned.OutputPath, jobErr))
			continue
		}

		var itemProgress func(engine.EnhanceProgressEvent)
		if onProgress != nil {
			itemProgress = func(evt engine.EnhanceProgressEvent) {
				overall := overallBatchPercent(index, total, evt.Percent)
				stage := strings.TrimSpace(evt.Stage)
				if stage == "" {
					stage = jobs.StatusRunning
				}
				message := strings.TrimSpace(evt.Message)
				if message == "" {
					message = stage
				}
				onProgress(models.JobProgress{
					Current: overall,
					Total:   jobProgressTotal,
					Stage:   stage,
					Message: message,
				})
			}
		}

		enhanceErr := engine.Enhance(ctx, t.probe, t.filters, t.runner, enhanceReq, itemProgress)
		if enhanceErr != nil {
			jobErr := mapVideoError(enhanceErr)
			if firstErr == nil {
				firstErr = jobErr
			}
			items = append(items, videoPlanFailureItem(enhanceReq.InputPath, enhanceReq.OutputPath, jobErr))
			continue
		}

		item := models.JobResultItem{
			InputPath:   enhanceReq.InputPath,
			OutputPath:  enhanceReq.OutputPath,
			Outputs:     []string{enhanceReq.OutputPath},
			OutputCount: 1,
			Success:     true,
			Message:     "Video enhancement successful",
		}
		items = append(items, item)
	}

	if firstErr != nil {
		return items, firstErr
	}

	return items, nil
}

func enhanceRequestFromPlan(planned models.PlannedOutput, effectiveOptions map[string]any) (engine.EnhanceRequest, *engine.VideoError) {
	rawOptions := map[string]any{}
	preset := optionString(effectiveOptions, "preset")
	if preset != "" {
		rawOptions["preset"] = preset
	}
	if preset == engine.EnhancePresetCustom {
		for _, key := range []string{"stabilize", "shakiness", "smoothing", "denoise", "deband", "deflicker", "deinterlace"} {
			if value, ok := effectiveOptions[key]; ok {
				rawOptions[key] = value
			}
		}
	}
	options, optionsErr := engine.ResolveEnhanceOptions(rawOptions)
	if optionsErr != nil {
		return engine.EnhanceRequest{}, optionsErr
	}

	qualityPreset := optionString(effectiveOptions, "qualityPreset")
	if qualityPreset == "" {
		qualityPreset = engine.EnhanceQualityPreset
	}

	return engine.EnhanceRequest{
		InputPath:     planned.InputPath,
		OutputPath:    planned.OutputPath,
		TargetFormat:  engine.OutputFormatForInput(planned.InputPath),
		QualityPreset: qualityPreset,
		Options:       options,
	}, nil
}

func videoEnhancePlanMessage(count int) string {
	if count == 1 {
		return "Ready to enhance 1 video."
	}
	return fmt.Sprintf("Ready to enhance %d videos.", count)
}
