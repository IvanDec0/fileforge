package image

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"fileforge-desktop/internal/models"
	"fileforge-desktop/internal/outputplan"
)

const (
	// ToolIDImageCompare compares a base image and a revised image pixel by pixel.
	ToolIDImageCompare = "tool.image.compare"

	imageCompareOutputSuffix = "_compare"

	imageCompareOptionThreshold = "threshold"

	imageCompareTempDirPattern   = ".fileforge-image-compare-*"
	imageCompareOptionIntLimit   = 1 << 20
	imageCompareOutputKindDir    = "directory"
	imageCompareFallbackFileStem = "image"
)

// ImageCompareTool compares two images (base first, revised second) and writes
// a deterministic report plus an optional red-on-white diff image into a
// collision-safe folder. It is a single-job tool: the pair is compared
// together, not batch-expanded.
type ImageCompareTool struct{}

func NewImageCompareTool() *ImageCompareTool {
	return &ImageCompareTool{}
}

func (t *ImageCompareTool) ID() string {
	return ToolIDImageCompare
}

func (t *ImageCompareTool) Capability() string {
	return ToolIDImageCompare
}

func (t *ImageCompareTool) Manifest() models.ToolManifest {
	return models.ToolManifest{
		ToolID:           t.ID(),
		Name:             "Image Compare",
		Description:      "Compare two images with pixel metrics, a size-mismatch report and a red-on-white diff image",
		Domain:           "image",
		Capability:       t.Capability(),
		Version:          "1.0",
		SupportsSingle:   true,
		SupportsBatch:    false,
		InputExtensions:  append([]string(nil), imageInputExtensions...),
		OutputExtensions: []string{"json", "png"},
		RuntimeDeps:      []string{"libvips"},
		Tags:             []string{"image", "compare", "diff", "report"},
		ResourceClass:    "cpu",
		MaxWorkers:       1,
	}
}

func (t *ImageCompareTool) RuntimeState(_ context.Context) models.ToolRuntimeState {
	return models.ToolRuntimeState{Status: "enabled", Healthy: true}
}

func (t *ImageCompareTool) Validate(ctx context.Context, req models.JobRequest) *models.JobError {
	_, planErr := t.Plan(ctx, req)
	return planErr
}

// Plan validates the pair, options, image headers and output folder, then
// resolves one collision-safe `<stem>_compare` directory without writing
// anything. The directory name uses the base (first) input's stem.
func (t *ImageCompareTool) Plan(_ context.Context, req models.JobRequest) (models.PlanJobResponse, *models.JobError) {
	plan := models.PlanJobResponse{Outputs: []models.PlannedOutput{}}

	parsed, parseErr := imageCompareReqFields(req)
	if parseErr != nil {
		return planFailure(plan, parseErr)
	}

	baseInfo, baseErr := InspectImageCompareInput(parsed.BasePath)
	if baseErr != nil {
		return planFailure(plan, mapImageCompareError(baseErr))
	}
	revisedInfo, revisedErr := InspectImageCompareInput(parsed.RevisedPath)
	if revisedErr != nil {
		return planFailure(plan, mapImageCompareError(revisedErr))
	}

	targetDir := parsed.OutputDir
	if targetDir == "" {
		targetDir = filepath.Dir(parsed.BasePath)
	}
	targetDir = filepath.Clean(targetDir)
	if dirErr := validateImageCompareOutputDir(targetDir); dirErr != nil {
		return planFailure(plan, dirErr)
	}

	used := map[string]struct{}{}
	outputplan.MarkUsed(used, parsed.BasePath)
	outputplan.MarkUsed(used, parsed.RevisedPath)

	baseName := imageCompareOutputBaseName(parsed.BasePath)
	outputPath, adjusted := outputplan.UniqueDirPath(targetDir, baseName, used)
	planned := models.PlannedOutput{
		InputPath:  parsed.BasePath,
		OutputPath: outputPath,
		OutputKind: imageCompareOutputKindDir,
	}
	warnings := make([]string, 0, 2)
	if adjusted {
		planned.Adjusted = true
		planned.Warnings = append(planned.Warnings, fmt.Sprintf(
			"%s already exists. Saving to %s.",
			baseName,
			filepath.Base(outputPath),
		))
		warnings = append(warnings, planned.Warnings...)
	}
	if baseInfo.Width != revisedInfo.Width || baseInfo.Height != revisedInfo.Height {
		warnings = append(warnings, fmt.Sprintf(
			"Image sizes differ (%dx%d vs %dx%d); the report will record sizeMismatch and skip pixel comparison.",
			baseInfo.Width, baseInfo.Height, revisedInfo.Width, revisedInfo.Height,
		))
	}

	plan.Success = true
	plan.Message = "Ready to compare 2 images."
	plan.Outputs = []models.PlannedOutput{planned}
	plan.Warnings = warnings
	plan.EffectiveOptions = map[string]any{
		imageCompareOptionThreshold: parsed.Threshold,
	}

	return plan, nil
}

func imageCompareOutputBaseName(inputPath string) string {
	stem := strings.TrimSpace(strings.TrimSuffix(filepath.Base(inputPath), filepath.Ext(inputPath)))
	if stem == "" {
		stem = imageCompareFallbackFileStem
	}

	return stem + imageCompareOutputSuffix
}

func validateImageCompareOutputDir(outputDir string) *models.JobError {
	info, statErr := os.Stat(outputDir)
	if statErr != nil {
		if errors.Is(statErr, os.ErrNotExist) {
			return models.NewCanonicalJobError(
				ErrorCodeImageCompareOutputDirInvalid,
				fmt.Sprintf("The output folder does not exist: %s", outputDir),
				map[string]any{"outputDir": outputDir},
			)
		}
		return models.NewCanonicalJobError(
			ErrorCodeImageCompareOutputDirInvalid,
			fmt.Sprintf("The output folder cannot be used: %s", outputDir),
			map[string]any{"outputDir": outputDir},
		)
	}
	if !info.IsDir() {
		return models.NewCanonicalJobError(
			ErrorCodeImageCompareOutputDirInvalid,
			fmt.Sprintf("%s is not a folder.", outputDir),
			map[string]any{"outputDir": outputDir},
		)
	}

	return nil
}

func (t *ImageCompareTool) ExecuteSingle(ctx context.Context, req models.JobRequest) (models.JobResultItem, *models.JobError) {
	return t.ExecuteSingleWithProgress(ctx, req, nil)
}

// ExecuteSingleWithProgress resolves the plan once and executes exactly that
// plan, reporting stage-level progress for the one-item job.
func (t *ImageCompareTool) ExecuteSingleWithProgress(ctx context.Context, req models.JobRequest, onProgress func(models.JobProgress)) (models.JobResultItem, *models.JobError) {
	parsed, parseErr := imageCompareReqFields(req)
	if parseErr != nil {
		return imageFailureItem(firstInputPath(req.InputPaths), "", parseErr), parseErr
	}

	plan, planErr := t.Plan(ctx, req)
	if planErr != nil {
		return imageFailureItem(parsed.BasePath, plannedOutputPath(plan), planErr), planErr
	}

	if onProgress != nil {
		onProgress(models.JobProgress{Current: 0, Total: 1, Stage: models.JobStatusRunning, Message: "comparing 1/1"})
	}

	items, execErr := t.ExecutePlan(ctx, req, plan, onProgress)
	if len(items) > 0 {
		if !items[0].Success && items[0].Error != nil {
			return items[0], items[0].Error
		}
		return items[0], execErr
	}

	jobErr := execErr
	if jobErr == nil {
		jobErr = models.NewCanonicalJobError(ErrorCodeImageCompareExecutionMissing, "compare execution returned no result", nil)
	}

	return imageFailureItem(parsed.BasePath, plannedOutputPath(plan), jobErr), jobErr
}

// ExecutePlan compares the pair into every planned directory. Outputs are
// staged inside the destination folder and published with a single rename, so
// a failed or cancelled run never leaves a partial report behind and an
// existing folder is never overwritten.
func (t *ImageCompareTool) ExecutePlan(ctx context.Context, req models.JobRequest, plan models.PlanJobResponse, onProgress func(models.JobProgress)) ([]models.JobResultItem, *models.JobError) {
	parsed, parseErr := imageCompareReqFields(req)
	if parseErr != nil {
		return nil, parseErr
	}
	threshold := plannedImageCompareThreshold(plan.EffectiveOptions, parsed.Threshold)

	if len(plan.Outputs) == 0 {
		jobErr := models.NewCanonicalJobError(ErrorCodeImageCompareExecutionMissing, "the compare plan resolved no output folder", nil)
		return nil, jobErr
	}

	items := make([]models.JobResultItem, 0, len(plan.Outputs))
	for _, planned := range plan.Outputs {
		if ctxErr := ctx.Err(); ctxErr != nil {
			jobErr := &models.JobError{Code: "CANCELED", Message: ctxErr.Error()}
			return append(items, imageFailureItem(planned.InputPath, planned.OutputPath, jobErr)), jobErr
		}

		item, jobErr := t.executeCompareOutput(ctx, parsed, threshold, planned)
		items = append(items, item)
		if jobErr != nil {
			if ctxErr := ctx.Err(); ctxErr != nil {
				jobErr = &models.JobError{Code: "CANCELED", Message: ctxErr.Error()}
				items[len(items)-1].Error = jobErr
			}
			return items, jobErr
		}

		if onProgress != nil {
			onProgress(models.JobProgress{Current: 1, Total: 1, Stage: models.JobStatusSuccess, Message: item.Message})
		}
	}

	return items, nil
}

func (t *ImageCompareTool) executeCompareOutput(
	ctx context.Context,
	parsed imageCompareRequestFields,
	threshold int,
	planned models.PlannedOutput,
) (models.JobResultItem, *models.JobError) {
	outputPath := strings.TrimSpace(planned.OutputPath)
	if outputPath == "" {
		jobErr := models.NewCanonicalJobError(ErrorCodeImageCompareOptionInvalid, "the compare plan has no output folder", nil)
		return imageFailureItem(planned.InputPath, outputPath, jobErr), jobErr
	}

	destination := filepath.Dir(outputPath)
	stagingDir, stagingErr := os.MkdirTemp(destination, imageCompareTempDirPattern)
	if stagingErr != nil {
		jobErr := models.NewCanonicalJobError(ErrorCodeImageCompareOutputWriteFailed, "could not prepare the compare output folder", map[string]any{
			"cause": stagingErr.Error(),
		})
		return imageFailureItem(planned.InputPath, outputPath, jobErr), jobErr
	}
	published := false
	defer func() {
		if !published {
			_ = os.RemoveAll(stagingDir)
		}
	}()

	result, compareErr := CompareImages(ctx, ImageCompareRequest{
		BasePath:    parsed.BasePath,
		RevisedPath: parsed.RevisedPath,
		OutputDir:   stagingDir,
	}, ImageCompareOptions{Threshold: threshold})
	if compareErr != nil {
		jobErr := mapImageCompareError(compareErr)
		return imageFailureItem(planned.InputPath, outputPath, jobErr), jobErr
	}

	if _, statErr := os.Stat(outputPath); statErr == nil {
		jobErr := models.NewCanonicalJobError(ErrorCodeImageCompareOutputExists, fmt.Sprintf("output folder already exists: %s", filepath.Base(outputPath)), map[string]any{
			"outputPath": outputPath,
		})
		return imageFailureItem(planned.InputPath, outputPath, jobErr), jobErr
	} else if !errors.Is(statErr, os.ErrNotExist) {
		jobErr := models.NewCanonicalJobError(ErrorCodeImageComparePublishFailed, fmt.Sprintf("output folder is not accessible: %s", filepath.Base(outputPath)), map[string]any{
			"cause": statErr.Error(),
		})
		return imageFailureItem(planned.InputPath, outputPath, jobErr), jobErr
	}

	if renameErr := os.Rename(stagingDir, outputPath); renameErr != nil {
		jobErr := models.NewCanonicalJobError(ErrorCodeImageComparePublishFailed, "the compare folder could not be moved into place", map[string]any{
			"reason": boundedImageCompareReason(renameErr),
		})
		return imageFailureItem(planned.InputPath, outputPath, jobErr), jobErr
	}
	published = true

	reportPath := filepath.Join(outputPath, ImageCompareReportFile)
	outputs := make([]string, 0, 1+len(result.DiffFiles))
	outputs = append(outputs, reportPath)
	for _, relative := range result.DiffFiles {
		outputs = append(outputs, filepath.Join(outputPath, filepath.FromSlash(relative)))
	}

	item := models.JobResultItem{
		InputPath:   planned.InputPath,
		OutputPath:  outputPath,
		Outputs:     outputs,
		OutputCount: len(outputs),
		Success:     true,
		Message:     imageCompareSuccessMessage(result.Report),
		Details: map[string]any{
			"outputPath":          outputPath,
			"reportPath":          reportPath,
			"reportSchemaVersion": result.Report.SchemaVersion,
			"threshold":           result.Report.Threshold,
			"sizeMismatch":        result.Report.SizeMismatch,
			"base":                result.Report.Base,
			"revised":             result.Report.Revised,
			"metrics":             result.Report.Metrics,
			"diffImage":           result.Report.DiffImage,
			"warnings":            result.Report.Warnings,
		},
	}

	return item, nil
}

type imageCompareRequestFields struct {
	Mode        string
	BasePath    string
	RevisedPath string
	OutputDir   string
	Threshold   int
}

func imageCompareReqFields(req models.JobRequest) (imageCompareRequestFields, *models.JobError) {
	mode := strings.TrimSpace(req.Mode)
	if mode != "single" {
		return imageCompareRequestFields{}, models.NewCanonicalJobError(ErrorCodeImageCompareOptionInvalid, "mode must be single", nil)
	}
	if len(req.InputPaths) != 2 {
		return imageCompareRequestFields{}, models.NewCanonicalJobError(
			ErrorCodeImageCompareInputCount,
			"exactly 2 image files are required: base first, revised second",
			map[string]any{"inputCount": len(req.InputPaths)},
		)
	}

	basePath := strings.TrimSpace(req.InputPaths[0])
	revisedPath := strings.TrimSpace(req.InputPaths[1])
	if basePath == "" || revisedPath == "" {
		return imageCompareRequestFields{}, models.NewCanonicalJobError(ErrorCodeImageCompareInputInvalid, "inputPath is required", nil)
	}

	unknown := make([]string, 0)
	for key := range req.Options {
		if key != "outputDir" && key != imageCompareOptionThreshold {
			unknown = append(unknown, key)
		}
	}
	if len(unknown) > 0 {
		sort.Strings(unknown)
		return imageCompareRequestFields{}, models.NewCanonicalJobError(
			ErrorCodeImageCompareOptionInvalid,
			fmt.Sprintf("unknown option(s): %s", strings.Join(unknown, ", ")),
			map[string]any{"options": unknown},
		)
	}

	threshold, thresholdErr := parseImageCompareThreshold(req.Options)
	if thresholdErr != nil {
		return imageCompareRequestFields{}, thresholdErr
	}

	outputDir := strings.TrimSpace(req.OutputDir)
	if outputDir == "" {
		outputDir = convertOptionString(req.Options, "outputDir")
	}
	if outputDir != "" {
		outputDir = filepath.Clean(outputDir)
	}

	return imageCompareRequestFields{
		Mode:        mode,
		BasePath:    basePath,
		RevisedPath: revisedPath,
		OutputDir:   outputDir,
		Threshold:   threshold,
	}, nil
}

func parseImageCompareThreshold(options map[string]any) (int, *models.JobError) {
	if options == nil {
		return ImageCompareDefaultThreshold, nil
	}
	raw, exists := options[imageCompareOptionThreshold]
	if !exists || raw == nil {
		return ImageCompareDefaultThreshold, nil
	}

	var value float64
	switch typed := raw.(type) {
	case int:
		value = float64(typed)
	case int8:
		value = float64(typed)
	case int16:
		value = float64(typed)
	case int32:
		value = float64(typed)
	case int64:
		value = float64(typed)
	case uint:
		value = float64(typed)
	case uint8:
		value = float64(typed)
	case uint16:
		value = float64(typed)
	case uint32:
		value = float64(typed)
	case uint64:
		value = float64(typed)
	case float32:
		value = float64(typed)
	case float64:
		value = typed
	case json.Number:
		parsed, err := typed.Float64()
		if err != nil {
			return 0, models.NewCanonicalJobError(ErrorCodeImageCompareThresholdInvalid, "options.threshold must be a whole number", nil)
		}
		value = parsed
	default:
		return 0, models.NewCanonicalJobError(ErrorCodeImageCompareThresholdInvalid, "options.threshold must be a whole number", nil)
	}

	if math.IsNaN(value) || math.IsInf(value, 0) || value != math.Trunc(value) || value < -imageCompareOptionIntLimit || value > imageCompareOptionIntLimit {
		return 0, models.NewCanonicalJobError(ErrorCodeImageCompareThresholdInvalid, "options.threshold must be a whole number", nil)
	}
	if int(value) < ImageCompareMinThreshold || int(value) > ImageCompareMaxThreshold {
		return 0, models.NewCanonicalJobError(
			ErrorCodeImageCompareThresholdInvalid,
			fmt.Sprintf("threshold must be between %d and %d", ImageCompareMinThreshold, ImageCompareMaxThreshold),
			map[string]any{"threshold": int(value)},
		)
	}

	return int(value), nil
}

func plannedImageCompareThreshold(effective map[string]any, fallback int) int {
	if effective != nil {
		switch value := effective[imageCompareOptionThreshold].(type) {
		case int:
			return value
		case int32:
			return int(value)
		case int64:
			return int(value)
		case float64:
			if value == math.Trunc(value) {
				return int(value)
			}
		}
	}

	return fallback
}

func mapImageCompareError(err error) *models.JobError {
	var compareErr *ImageCompareError
	if !errors.As(err, &compareErr) {
		return &models.JobError{Code: "EXECUTION_ERROR", Message: err.Error()}
	}
	if compareErr.Code == "CANCELED" {
		return &models.JobError{Code: "CANCELED", Message: compareErr.Message}
	}

	return models.NewCanonicalJobError(compareErr.Code, compareErr.Message, compareErr.Details)
}

func imageCompareSuccessMessage(report ImageCompareReport) string {
	if report.SizeMismatch {
		return fmt.Sprintf(
			"Image sizes differ (%dx%d vs %dx%d); pixel comparison skipped.",
			report.Base.Width, report.Base.Height, report.Revised.Width, report.Revised.Height,
		)
	}
	if report.Metrics == nil {
		return "Images compared."
	}
	if report.Metrics.DiffPixels == 0 {
		return fmt.Sprintf("Images are identical (%dx%d, threshold %d).", report.Base.Width, report.Base.Height, report.Threshold)
	}

	return fmt.Sprintf(
		"Images differ: %d pixel(s) over threshold %d (MAE %.2f, SSIM %.4f).",
		report.Metrics.DiffPixels,
		report.Threshold,
		report.Metrics.MAE,
		report.Metrics.SSIM,
	)
}
