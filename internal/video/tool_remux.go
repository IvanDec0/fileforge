package video

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"fileforge-desktop/internal/models"
	"fileforge-desktop/internal/video/engine"
)

const (
	ToolIDVideoRemux = "tool.video.remux"

	videoRemuxOutputSuffix = "_remux"
)

// probeVideoStreams is a package variable so plan tests can simulate the
// source streams without ffprobe.
var probeVideoStreams = engine.ProbeStreams

type RemuxTool struct {
	probe  engine.RuntimeProbe
	runner engine.CommandRunner
}

func NewRemuxTool() *RemuxTool {
	return &RemuxTool{}
}

func NewRemuxToolWithDeps(probe engine.RuntimeProbe, runner engine.CommandRunner) *RemuxTool {
	return &RemuxTool{probe: probe, runner: runner}
}

func (t *RemuxTool) ID() string {
	return ToolIDVideoRemux
}

func (t *RemuxTool) Capability() string {
	return ToolIDVideoRemux
}

func (t *RemuxTool) Manifest() models.ToolManifest {
	return models.ToolManifest{
		ToolID:           t.ID(),
		Name:             "Video Remux",
		Description:      "Remux videos without re-encoding: select tracks, edit track tags, embed subtitles and switch containers",
		Domain:           "video",
		Capability:       t.Capability(),
		Version:          "1.0",
		SupportsSingle:   true,
		SupportsBatch:    false,
		InputExtensions:  []string{"mp4", "mov", "mkv", "webm"},
		OutputExtensions: []string{"mp4", "mov", "mkv", "webm"},
		RuntimeDeps:      []string{"ffmpeg", "ffprobe"},
		ResourceClass:    "external",
		MaxWorkers:       1,
		Tags:             []string{"video", "remux", "tracks", "subtitles", "chapters", "ffmpeg"},
	}
}

func (t *RemuxTool) RuntimeState(ctx context.Context) models.ToolRuntimeState {
	if err := resolveRuntimeProbe(t.probe).Check(ctx); err != nil {
		return models.ToolRuntimeState{Status: "degraded", Healthy: false, Reason: err.Error()}
	}

	return models.ToolRuntimeState{Status: "enabled", Healthy: true}
}

func (t *RemuxTool) Validate(ctx context.Context, req models.JobRequest) *models.JobError {
	_, planErr := t.Plan(ctx, req)
	return planErr
}

// Plan probes the input streams, validates tracks/subtitles/container
// compatibility and resolves a collision-safe <stem>_remux.<ext> output without
// writing anything.
func (t *RemuxTool) Plan(ctx context.Context, req models.JobRequest) (models.PlanJobResponse, *models.JobError) {
	plan := models.PlanJobResponse{Outputs: []models.PlannedOutput{}}

	if runtimeErr := checkRemuxRuntime(ctx, t.probe); runtimeErr != nil {
		return planFailure(plan, runtimeErr)
	}

	if strings.TrimSpace(req.Mode) != "single" {
		return planFailure(plan, remuxJobError(engine.ErrorCodeVideoRemuxValidation, "mode must be single"))
	}
	if len(req.InputPaths) != 1 {
		return planFailure(plan, remuxJobError(engine.ErrorCodeVideoRemuxValidation, "exactly 1 input video is required"))
	}

	inputPath := strings.TrimSpace(req.InputPaths[0])
	if inputPath == "" {
		return planFailure(plan, remuxJobError(engine.ErrorCodeVideoRemuxValidation, "inputPaths must not contain empty values"))
	}

	info, statErr := os.Stat(inputPath)
	if statErr != nil {
		if os.IsNotExist(statErr) {
			return planFailure(plan, remuxJobError(engine.ErrorCodeVideoRemuxInputNotFound, fmt.Sprintf("input does not exist: %s", inputPath)))
		}
		return planFailure(plan, remuxJobError(engine.ErrorCodeVideoRemuxInputNotFound, fmt.Sprintf("input is not accessible: %s", inputPath)))
	}
	if info.IsDir() || !info.Mode().IsRegular() {
		return planFailure(plan, remuxJobError(engine.ErrorCodeVideoRemuxInputUnsupported, fmt.Sprintf("%s is not a video file", filepath.Base(inputPath))))
	}
	extension := strings.TrimPrefix(strings.ToLower(filepath.Ext(inputPath)), ".")
	if !engine.IsRemuxInputExtension(extension) {
		return planFailure(plan, remuxJobError(engine.ErrorCodeVideoRemuxInputUnsupported, fmt.Sprintf("remux does not support .%s input; use mp4, mov, mkv or webm", extension)))
	}

	options, optionsErr := engine.ResolveRemuxOptions(req.Options)
	if optionsErr != nil {
		return planFailure(plan, mapVideoError(optionsErr))
	}

	source, probeErr := probeVideoStreams(ctx, inputPath)
	if probeErr != nil {
		return planFailure(plan, mapVideoError(probeErr))
	}

	remuxPlan, planErr := engine.ResolveRemuxPlan(source, inputPath, options)
	if planErr != nil {
		return planFailure(plan, mapVideoError(planErr))
	}

	outputDir := strings.TrimSpace(req.OutputDir)
	if outputDir == "" {
		outputDir = optionString(req.Options, "outputDir")
	}
	if outputDir != "" {
		outputDir = filepath.Clean(outputDir)
		if dirErr := engine.ValidateRemuxOutputDir(outputDir); dirErr != nil {
			return planFailure(plan, mapVideoError(dirErr))
		}
	}

	reservedPaths := make([]string, 0, 1+len(options.AddSubtitles))
	reservedPaths = append(reservedPaths, inputPath)
	for _, subtitle := range options.AddSubtitles {
		reservedPaths = append(reservedPaths, subtitle.Path)
	}
	used := reserveInputPaths(reservedPaths)
	planned := planAutoVideoOutput(inputPath, outputDir, videoRemuxOutputSuffix, remuxPlan.OutputExtension, used)

	warnings := make([]string, 0, len(planned.Warnings)+len(remuxPlan.Warnings))
	warnings = append(warnings, planned.Warnings...)
	warnings = append(warnings, remuxPlan.Warnings...)

	plan.Success = true
	plan.Message = "Ready to remux 1 video."
	plan.Outputs = []models.PlannedOutput{planned}
	plan.Warnings = warnings
	plan.EffectiveOptions = map[string]any{
		"container":       options.Container,
		"outputContainer": remuxPlan.OutputExtension,
		"tracks":          engine.RemuxTracksJSON(options.Tracks),
		"addSubtitles":    engine.RemuxSubtitlesJSON(options.AddSubtitles),
	}

	return plan, nil
}

func (t *RemuxTool) ExecuteSingle(ctx context.Context, req models.JobRequest) (models.JobResultItem, *models.JobError) {
	return t.ExecuteSingleWithProgress(ctx, req, nil)
}

func (t *RemuxTool) ExecuteSingleWithProgress(ctx context.Context, req models.JobRequest, onProgress func(models.JobProgress)) (models.JobResultItem, *models.JobError) {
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
		jobErr = remuxJobError(engine.ErrorCodeVideoRemuxFailed, "video remux execution returned no result")
	}

	return videoPlanFailureItem(firstInputPath(req.InputPaths), firstPlannedOutputPath(plan), jobErr), jobErr
}

// ExecutePlan executes exactly the outputs resolved by Plan. The plan carries
// the normalized remux options so a retry plan only processes its own outputs.
func (t *RemuxTool) ExecutePlan(ctx context.Context, req models.JobRequest, plan models.PlanJobResponse, onProgress func(models.JobProgress)) ([]models.JobResultItem, *models.JobError) {
	if len(plan.Outputs) == 0 {
		jobErr := remuxJobError(engine.ErrorCodeVideoRemuxFailed, "video remux execution returned no planned output")
		return nil, jobErr
	}

	options, optionsErr := remuxOptionsFromEffective(plan.EffectiveOptions)
	if optionsErr != nil {
		options, optionsErr = engine.ResolveRemuxOptions(req.Options)
		if optionsErr != nil {
			return nil, mapVideoError(optionsErr)
		}
	}

	items := make([]models.JobResultItem, 0, len(plan.Outputs))
	var firstErr *models.JobError

	for _, planned := range plan.Outputs {
		select {
		case <-ctx.Done():
			jobErr := remuxJobError(engine.ErrorCodeVideoRemuxCancelled, "video remux canceled")
			items = append(items, videoPlanFailureItem(planned.InputPath, planned.OutputPath, jobErr))
			if firstErr == nil {
				firstErr = jobErr
			}
			return items, firstErr
		default:
		}

		var engineProgress func(percent float64, message string)
		if onProgress != nil {
			engineProgress = func(percent float64, _ string) {
				current := jobProgressPercent(percent)
				message := fmt.Sprintf("Remuxing video… %d%%", current)
				if percent >= 100 {
					message = "Video remux completed"
				}
				onProgress(models.JobProgress{
					Current: current,
					Total:   jobProgressTotal,
					Stage:   "video.remux",
					Message: message,
				})
			}
		}

		result, remuxErr := engine.Remux(ctx, t.probe, t.runner, engine.RemuxRequest{
			InputPath:  planned.InputPath,
			OutputPath: planned.OutputPath,
			Options:    options,
		}, engineProgress)
		if remuxErr != nil {
			jobErr := mapVideoError(remuxErr)
			items = append(items, videoPlanFailureItem(planned.InputPath, planned.OutputPath, jobErr))
			if firstErr == nil {
				firstErr = jobErr
			}
			continue
		}

		items = append(items, remuxSuccessItem(planned, result))
		if onProgress != nil {
			onProgress(models.JobProgress{
				Current: jobProgressTotal,
				Total:   jobProgressTotal,
				Stage:   "video.remux",
				Message: "Video remux successful",
			})
		}
	}

	if firstErr != nil {
		return items, firstErr
	}

	return items, nil
}

func remuxOptionsFromEffective(effective map[string]any) (engine.RemuxOptions, *engine.VideoError) {
	if len(effective) == 0 {
		return engine.RemuxOptions{}, &engine.VideoError{Code: engine.ErrorCodeVideoRemuxOptionsInvalid, Message: "the plan has no effective options"}
	}
	raw := make(map[string]any, 3)
	for _, key := range []string{"container", "tracks", "addSubtitles"} {
		if value, ok := effective[key]; ok {
			raw[key] = value
		}
	}

	return engine.ResolveRemuxOptions(raw)
}

func remuxSuccessItem(planned models.PlannedOutput, result engine.RemuxResult) models.JobResultItem {
	counts := map[string]int{}
	for _, stream := range result.Streams {
		switch stream.CodecType {
		case engine.StreamTypeVideo:
			counts["video"]++
		case engine.StreamTypeAudio:
			counts["audio"]++
		case engine.StreamTypeSubtitle:
			counts["subtitle"]++
		case engine.StreamTypeAttachment:
			counts["attachment"]++
		}
	}

	details := map[string]any{
		"container":       result.OutputExtension,
		"videoStreams":    counts["video"],
		"audioStreams":    counts["audio"],
		"subtitleStreams": counts["subtitle"],
		"chapters":        result.Chapters,
		"durationSeconds": result.DurationSeconds,
	}
	if counts["attachment"] > 0 {
		details["attachmentStreams"] = counts["attachment"]
	}
	if len(result.Warnings) > 0 {
		details["warnings"] = result.Warnings
	}

	return models.JobResultItem{
		InputPath:   planned.InputPath,
		OutputPath:  planned.OutputPath,
		Outputs:     []string{planned.OutputPath},
		OutputCount: 1,
		Success:     true,
		Message: fmt.Sprintf(
			"Remuxed without re-encoding: %d video, %d audio, %d subtitle track(s).",
			counts["video"], counts["audio"], counts["subtitle"],
		),
		Details: details,
	}
}

func checkRemuxRuntime(ctx context.Context, probe engine.RuntimeProbe) *models.JobError {
	if err := resolveRuntimeProbe(probe).Check(ctx); err != nil {
		var videoErr *engine.VideoError
		if errors.As(err, &videoErr) && videoErr != nil {
			switch videoErr.Code {
			case engine.ErrorCodeRuntimeFFmpegNotFound:
				return remuxJobError(engine.ErrorCodeVideoRemuxFfmpegMissing, "ffmpeg binary was not found in PATH")
			case engine.ErrorCodeRuntimeFFprobeNotFound:
				return remuxJobError(engine.ErrorCodeVideoRemuxProbeMissing, "ffprobe binary was not found in PATH")
			}
		}
		return mapVideoError(err)
	}

	return nil
}

func remuxJobError(code, message string) *models.JobError {
	return models.NewJobError(code, code, message, nil)
}
