package video

import (
	"context"
	"fmt"
	"path/filepath"
	"strings"

	"fileforge-desktop/internal/models"
	"fileforge-desktop/internal/video/engine"
)

const (
	// ToolIDVideoSubtitles is the pure-Go SRT/WebVTT/ASS subtitle tool.
	ToolIDVideoSubtitles = "tool.video.subtitles"

	subtitleConvertSuffix = ""
	subtitleRetimeSuffix  = "_retimed"
	subtitleFixSuffix     = "_fixed"
)

// SubtitlesTool converts, retimes and repairs subtitle files in-process with
// no external dependencies.
type SubtitlesTool struct{}

func NewSubtitlesTool() *SubtitlesTool {
	return &SubtitlesTool{}
}

func (t *SubtitlesTool) ID() string {
	return ToolIDVideoSubtitles
}

func (t *SubtitlesTool) Capability() string {
	return ToolIDVideoSubtitles
}

func (t *SubtitlesTool) Manifest() models.ToolManifest {
	return models.ToolManifest{
		ToolID:           t.ID(),
		Name:             "Video Subtitles",
		Description:      "Convert, retime and fix SRT, WebVTT and ASS subtitles locally",
		Domain:           "video",
		Capability:       t.Capability(),
		Version:          "1.0",
		SupportsSingle:   true,
		SupportsBatch:    true,
		InputExtensions:  engine.SubtitleInputExtensions(),
		OutputExtensions: engine.SubtitleOutputExtensions(),
		RuntimeDeps:      []string{},
		ResourceClass:    "cpu",
		MaxWorkers:       1,
		Tags:             []string{"video", "subtitles", "srt", "vtt", "ass", "retime", "fix", "convert"},
	}
}

func (t *SubtitlesTool) RuntimeState(_ context.Context) models.ToolRuntimeState {
	return models.ToolRuntimeState{Status: "enabled", Healthy: true}
}

func (t *SubtitlesTool) Validate(ctx context.Context, req models.JobRequest) *models.JobError {
	_, planErr := t.Plan(ctx, req)
	return planErr
}

// Plan validates the mode, options and inputs, detects each input format and
// resolves one collision-safe output per input without writing anything.
// Convert writes <stem>.<format>; retime and fix preserve the detected source
// format with _retimed/_fixed suffixes. Existing files and sibling inputs are
// never reused.
func (t *SubtitlesTool) Plan(_ context.Context, req models.JobRequest) (models.PlanJobResponse, *models.JobError) {
	plan := models.PlanJobResponse{Outputs: []models.PlannedOutput{}}

	mode := strings.TrimSpace(req.Mode)
	switch mode {
	case "single":
		if len(req.InputPaths) != 1 {
			return planFailure(plan, subtitleJobError(engine.ErrorCodeVideoSubtitleValidation, "exactly 1 subtitle file is required", nil))
		}
	case "batch":
		if len(req.InputPaths) < 1 {
			return planFailure(plan, subtitleJobError(engine.ErrorCodeVideoSubtitleValidation, "at least 1 subtitle file is required", nil))
		}
	default:
		return planFailure(plan, subtitleJobError(engine.ErrorCodeVideoSubtitleValidation, "mode must be single or batch", nil))
	}

	options, optionsErr := engine.ResolveSubtitleOptions(req.Options)
	if optionsErr != nil {
		return planFailure(plan, mapVideoError(optionsErr))
	}

	outputDir := strings.TrimSpace(req.OutputDir)
	if outputDir == "" {
		outputDir = optionString(req.Options, "outputDir")
	}
	if outputDir != "" {
		outputDir = filepath.Clean(outputDir)
		if dirErr := engine.ValidateSubtitleOutputDir(outputDir); dirErr != nil {
			return planFailure(plan, mapVideoError(dirErr))
		}
	}

	used := reserveInputPaths(req.InputPaths)
	outputs := make([]models.PlannedOutput, 0, len(req.InputPaths))
	warnings := make([]string, 0, len(req.InputPaths)+1)
	crossFormatWarningAdded := false

	for _, rawInputPath := range req.InputPaths {
		inputPath := strings.TrimSpace(rawInputPath)
		if inputPath == "" {
			return planFailure(plan, subtitleJobError(engine.ErrorCodeVideoSubtitleValidation, "inputPaths must not contain empty values", nil))
		}

		info, infoErr := engine.InspectSubtitleInput(inputPath)
		if infoErr != nil {
			plan.Outputs = outputs
			return planFailure(plan, mapVideoError(infoErr))
		}

		suffix := subtitleConvertSuffix
		extension := options.Format
		switch options.Mode {
		case engine.SubtitleModeConvert:
			suffix = subtitleConvertSuffix
			extension = options.Format
		case engine.SubtitleModeRetime:
			suffix = subtitleRetimeSuffix
			extension = string(info.Format)
		case engine.SubtitleModeFix:
			suffix = subtitleFixSuffix
			extension = string(info.Format)
		}

		planned := planAutoVideoOutput(inputPath, outputDir, suffix, extension, used)
		outputs = append(outputs, planned)
		warnings = append(warnings, planned.Warnings...)

		if options.Mode == engine.SubtitleModeConvert && string(info.Format) != options.Format && !crossFormatWarningAdded {
			if info.Format == "ass" || options.Format == "ass" {
				warnings = append(warnings, "Conversion is best-effort: ASS override tags are stripped for SRT/WebVTT output and SRT/WebVTT styling tags stay as plain text in ASS.")
				crossFormatWarningAdded = true
			}
		}
	}

	plan.Success = true
	plan.Message = subtitlePlanMessage(options.Mode, len(outputs))
	plan.Outputs = outputs
	plan.Warnings = warnings
	plan.EffectiveOptions = subtitleEffectiveOptions(options)

	return plan, nil
}

func (t *SubtitlesTool) ExecuteSingle(ctx context.Context, req models.JobRequest) (models.JobResultItem, *models.JobError) {
	return t.ExecuteSingleWithProgress(ctx, req, nil)
}

func (t *SubtitlesTool) ExecuteSingleWithProgress(ctx context.Context, req models.JobRequest, onProgress func(models.JobProgress)) (models.JobResultItem, *models.JobError) {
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
		jobErr = subtitleJobError(engine.ErrorCodeVideoSubtitleFailed, "subtitle execution returned no result", nil)
	}
	return videoPlanFailureItem(firstInputPath(req.InputPaths), firstPlannedOutputPath(plan), jobErr), jobErr
}

func (t *SubtitlesTool) ExecuteBatch(ctx context.Context, req models.JobRequest, onProgress func(models.JobProgress)) ([]models.JobResultItem, *models.JobError) {
	plan, planErr := t.Plan(ctx, req)
	if planErr != nil {
		return nil, planErr
	}
	return t.ExecutePlan(ctx, req, plan, onProgress)
}

// ExecutePlan processes exactly the outputs resolved by Plan in plan order.
// Failures are isolated per item so a batch reports partial success; a
// reduced retry plan only processes its own outputs.
func (t *SubtitlesTool) ExecutePlan(ctx context.Context, req models.JobRequest, plan models.PlanJobResponse, onProgress func(models.JobProgress)) ([]models.JobResultItem, *models.JobError) {
	options, optionsErr := engine.ResolveSubtitleOptions(plan.EffectiveOptions)
	if optionsErr != nil {
		// A legacy or hand-built plan without effective options falls back to
		// the request options; an invalid request is reported before any item.
		options, optionsErr = engine.ResolveSubtitleOptions(req.Options)
		if optionsErr != nil {
			return nil, mapVideoError(optionsErr)
		}
	}

	total := len(plan.Outputs)
	items := make([]models.JobResultItem, 0, total)
	var firstErr *models.JobError

	for index, planned := range plan.Outputs {
		select {
		case <-ctx.Done():
			cancelErr := mapVideoError(&engine.VideoError{Code: engine.ErrorCodeVideoSubtitleCancelled, Message: "subtitle job canceled", Cause: ctx.Err()})
			return items, cancelErr
		default:
		}

		if strings.TrimSpace(planned.InputPath) == "" || strings.TrimSpace(planned.OutputPath) == "" {
			itemErr := subtitleJobError(engine.ErrorCodeVideoSubtitleValidation, "the plan resolved an incomplete output", nil)
			items = append(items, videoPlanFailureItem(planned.InputPath, planned.OutputPath, itemErr))
			if firstErr == nil {
				firstErr = itemErr
			}
			continue
		}

		result, executeErr := engine.ExecuteSubtitle(ctx, engine.SubtitleRequest{
			InputPath:  planned.InputPath,
			OutputPath: planned.OutputPath,
			Options:    options,
		})
		if executeErr != nil {
			jobErr := mapVideoError(executeErr)
			items = append(items, videoPlanFailureItem(planned.InputPath, planned.OutputPath, jobErr))
			if firstErr == nil {
				firstErr = jobErr
			}
			if jobErr.Code == engine.ErrorCodeVideoSubtitleCancelled || ctx.Err() != nil {
				cancelled := mapVideoError(&engine.VideoError{Code: engine.ErrorCodeVideoSubtitleCancelled, Message: "subtitle job canceled", Cause: ctx.Err()})
				if firstErr != nil && firstErr.Code == engine.ErrorCodeVideoSubtitleCancelled {
					return items, firstErr
				}
				return items, cancelled
			}
			continue
		}

		item := subtitleSuccessItem(planned, options, result)
		items = append(items, item)
		if onProgress != nil {
			percent := jobProgressPercent(float64(index+1) / float64(max(total, 1)) * 100)
			onProgress(models.JobProgress{
				Current: percent,
				Total:   jobProgressTotal,
				Stage:   "subtitles.done",
				Message: item.Message,
			})
		}
	}

	if firstErr != nil {
		return items, firstErr
	}
	return items, nil
}

func subtitleSuccessItem(planned models.PlannedOutput, options engine.SubtitleOptions, result engine.SubtitleResult) models.JobResultItem {
	details := map[string]any{
		"inputFormat":  result.InputFormat,
		"outputFormat": result.OutputFormat,
		"inputCues":    result.InputCues,
		"outputCues":   result.OutputCues,
	}
	if len(result.Warnings) > 0 {
		details["warnings"] = result.Warnings
	}
	if result.FixReport != nil {
		details["overlapsFixed"] = result.FixReport.OverlapsFixed
		details["emptyDropped"] = result.FixReport.EmptyDropped
		details["invalidDropped"] = result.FixReport.InvalidDropped
		details["orderFixed"] = result.FixReport.OrderFixed
		details["changed"] = result.FixReport.Changed
	}

	message := subtitleResultMessage(options, result)
	if len(result.Warnings) > 0 {
		message += " " + strings.Join(result.Warnings, " ")
	}
	return models.JobResultItem{
		InputPath:   planned.InputPath,
		OutputPath:  planned.OutputPath,
		Outputs:     []string{planned.OutputPath},
		OutputCount: 1,
		Success:     true,
		Message:     message,
		Details:     details,
	}
}

func subtitleResultMessage(options engine.SubtitleOptions, result engine.SubtitleResult) string {
	switch options.Mode {
	case engine.SubtitleModeRetime:
		return fmt.Sprintf("Retimed %d cue(s).", result.OutputCues)
	case engine.SubtitleModeFix:
		if result.FixReport != nil && !result.FixReport.Changed {
			return "No changes were needed; a copy was written."
		}
		if result.FixReport != nil {
			return fmt.Sprintf(
				"Fixed subtitles: %d overlap(s) trimmed, %d empty cue(s) dropped, %d invalid cue(s) dropped.",
				result.FixReport.OverlapsFixed,
				result.FixReport.EmptyDropped,
				result.FixReport.InvalidDropped,
			)
		}
		return "Subtitles fixed."
	default:
		return fmt.Sprintf("Converted %d cue(s) to %s.", result.OutputCues, strings.ToUpper(result.OutputFormat))
	}
}

func subtitleEffectiveOptions(options engine.SubtitleOptions) map[string]any {
	effective := map[string]any{"mode": options.Mode}
	switch options.Mode {
	case engine.SubtitleModeConvert:
		effective["format"] = options.Format
	case engine.SubtitleModeRetime:
		effective["offsetSeconds"] = options.OffsetSeconds
		effective["scaleFactor"] = options.ScaleFactor
	case engine.SubtitleModeFix:
		effective["fixOverlaps"] = options.FixOverlaps
		effective["dropEmpty"] = options.DropEmpty
	}
	return effective
}

func subtitlePlanMessage(mode string, count int) string {
	verb := "convert"
	switch mode {
	case engine.SubtitleModeRetime:
		verb = "retime"
	case engine.SubtitleModeFix:
		verb = "fix"
	}
	if count == 1 {
		return fmt.Sprintf("Ready to %s 1 subtitle file.", verb)
	}
	return fmt.Sprintf("Ready to %s %d subtitle files.", verb, count)
}

func subtitleJobError(code, message string, details map[string]any) *models.JobError {
	return models.NewJobError(code, code, message, details)
}
