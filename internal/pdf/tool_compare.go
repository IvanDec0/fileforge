package pdf

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"fileforge-desktop/internal/models"
	"fileforge-desktop/internal/outputplan"
	"fileforge-desktop/internal/pdf/engine"
)

const (
	// ToolIDPDFCompare compares an original and a revised PDF page by page.
	ToolIDPDFCompare = "tool.pdf.compare"

	compareOutputSuffix = "_compare"

	compareOptionMode             = "mode"
	compareOptionVisualDPI        = "visualDpi"
	compareOptionThreshold        = "threshold"
	compareOptionIgnoreWhitespace = "ignoreWhitespace"

	compareTempDirPattern = ".fileforge-compare-*"
)

// PDFCompareTool compares two PDFs (original first, revised second) and writes
// a report plus highlighted diff images into a collision-safe folder. It is a
// single-job tool: the pair is compared together, not batch-expanded.
type PDFCompareTool struct {
	runner engine.CommandRunner
}

func NewPDFCompareTool() *PDFCompareTool {
	return &PDFCompareTool{}
}

// NewPDFCompareToolWithRunner injects a command runner for tests.
func NewPDFCompareToolWithRunner(runner engine.CommandRunner) *PDFCompareTool {
	return &PDFCompareTool{runner: runner}
}

func (t *PDFCompareTool) ID() string {
	return ToolIDPDFCompare
}

func (t *PDFCompareTool) Capability() string {
	return ToolIDPDFCompare
}

func (t *PDFCompareTool) Manifest() models.ToolManifest {
	return models.ToolManifest{
		ToolID:           t.ID(),
		Name:             "PDF Compare",
		Description:      "Compare two PDFs with per-page text line diffs, visual pixel metrics and diff images",
		Domain:           "pdf",
		Capability:       t.Capability(),
		Version:          "1.0",
		SupportsSingle:   true,
		SupportsBatch:    false,
		InputExtensions:  []string{"pdf"},
		OutputExtensions: []string{"json", "png"},
		RuntimeDeps:      []string{"pdftotext", "pdftoppm"},
		Tags:             []string{"pdf", "compare", "diff", "text", "visual", "report"},
		ResourceClass:    "cpu",
		MaxWorkers:       1,
	}
}

func (t *PDFCompareTool) RuntimeState(_ context.Context) models.ToolRuntimeState {
	if runtimeErr := engine.CheckCompareRuntime(engine.CompareModeBoth); runtimeErr != nil {
		return models.ToolRuntimeState{Status: "degraded", Healthy: false, Reason: runtimeErr.Message}
	}

	return models.ToolRuntimeState{Status: "enabled", Healthy: true}
}

func (t *PDFCompareTool) Validate(ctx context.Context, req models.JobRequest) *models.JobError {
	_, planErr := t.Plan(ctx, req)
	return planErr
}

// Plan validates the pair, options, runtime dependencies and output folder,
// then resolves one collision-safe `<stem>_compare` directory without writing
// anything. The directory name uses the original (first) input's stem.
func (t *PDFCompareTool) Plan(ctx context.Context, req models.JobRequest) (models.PlanJobResponse, *models.JobError) {
	plan := models.PlanJobResponse{Outputs: []models.PlannedOutput{}}

	parsed, parseErr := compareReqFields(req)
	if parseErr != nil {
		return planFailure(plan, parseErr)
	}

	for _, inputPath := range []string{parsed.BasePath, parsed.RevisedPath} {
		if inputErr := engine.ValidatePageOpInput(inputPath); inputErr != nil {
			return planFailure(plan, mapPageOpError(inputErr))
		}
	}

	targetDir := parsed.OutputDir
	if targetDir == "" {
		targetDir = filepath.Dir(parsed.BasePath)
	}
	targetDir = filepath.Clean(targetDir)
	if destErr := engine.ValidatePageOpDestination(targetDir); destErr != nil {
		return planFailure(plan, mapPageOpError(destErr))
	}

	if runtimeErr := engine.CheckCompareRuntime(parsed.Options.Mode); runtimeErr != nil {
		return planFailure(plan, mapCompareError(runtimeErr))
	}

	visual := parsed.Options.Mode != engine.CompareModeText
	baseInfo, baseErr := engine.InspectCompareDocument(ctx, parsed.BasePath, visual, parsed.Options.VisualDPI)
	if baseErr != nil {
		return planFailure(plan, mapCompareError(baseErr))
	}
	revisedInfo, revisedErr := engine.InspectCompareDocument(ctx, parsed.RevisedPath, visual, parsed.Options.VisualDPI)
	if revisedErr != nil {
		return planFailure(plan, mapCompareError(revisedErr))
	}

	used := make(map[string]struct{}, 2)
	outputplan.MarkUsed(used, parsed.BasePath)
	outputplan.MarkUsed(used, parsed.RevisedPath)

	planned := planPageOpDirectoryOutput(parsed.BasePath, targetDir, compareOutputSuffix, used)
	warnings := make([]string, 0, 3)
	warnings = append(warnings, planned.Warnings...)
	if baseInfo.PageCount != revisedInfo.PageCount {
		warnings = append(warnings, fmt.Sprintf(
			"%s has %d %s and %s has %d %s; extra pages are reported as added or removed without pixel comparison.",
			baseInfo.Name, baseInfo.PageCount, pluralizeWord("page", baseInfo.PageCount),
			revisedInfo.Name, revisedInfo.PageCount, pluralizeWord("page", revisedInfo.PageCount),
		))
	}
	if visual {
		warnings = append(warnings, "Pages are matched by page number; a page with a different size is padded with white at the top-left before pixel comparison.")
	}

	plan.Success = true
	plan.Message = "Ready to compare 2 PDFs."
	plan.Outputs = []models.PlannedOutput{planned}
	plan.Warnings = warnings
	plan.EffectiveOptions = map[string]any{
		compareOptionMode:             parsed.Options.Mode,
		compareOptionVisualDPI:        parsed.Options.VisualDPI,
		compareOptionThreshold:        parsed.Options.Threshold,
		compareOptionIgnoreWhitespace: parsed.Options.IgnoreWhitespace,
	}

	return plan, nil
}

func (t *PDFCompareTool) ExecuteSingle(ctx context.Context, req models.JobRequest) (models.JobResultItem, *models.JobError) {
	return t.ExecuteSingleWithProgress(ctx, req, nil)
}

// ExecuteSingleWithProgress resolves the plan once and executes exactly that
// plan while reporting page-level progress.
func (t *PDFCompareTool) ExecuteSingleWithProgress(ctx context.Context, req models.JobRequest, onProgress func(models.JobProgress)) (models.JobResultItem, *models.JobError) {
	parsed, parseErr := compareReqFields(req)
	if parseErr != nil {
		return pageOpFailureItem(firstInputPath(req.InputPaths), "", parseErr), parseErr
	}

	plan, planErr := t.Plan(ctx, req)
	if planErr != nil {
		return pageOpFailureItem(parsed.BasePath, pageOpPlannedOutputPath(plan), planErr), planErr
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
		jobErr = models.NewCanonicalJobError(engine.ErrorCodeCompareExecutionMissing, "compare execution returned no result", nil)
	}

	return pageOpFailureItem(parsed.BasePath, pageOpPlannedOutputPath(plan), jobErr), jobErr
}

// ExecutePlan compares the pair into every planned directory. Outputs are
// staged inside the destination folder and published with a single rename, so
// a failed or cancelled run never leaves a partial report behind and an
// existing folder is never overwritten.
func (t *PDFCompareTool) ExecutePlan(ctx context.Context, req models.JobRequest, plan models.PlanJobResponse, onProgress func(models.JobProgress)) ([]models.JobResultItem, *models.JobError) {
	parsed, parseErr := compareReqFields(req)
	if parseErr != nil {
		return nil, parseErr
	}
	options := plannedCompareOptions(plan.EffectiveOptions, parsed.Options)

	if len(plan.Outputs) == 0 {
		jobErr := models.NewCanonicalJobError(engine.ErrorCodeCompareExecutionMissing, "the compare plan resolved no output folder", nil)
		return nil, jobErr
	}

	items := make([]models.JobResultItem, 0, len(plan.Outputs))
	for _, planned := range plan.Outputs {
		if ctxErr := ctx.Err(); ctxErr != nil {
			jobErr := &models.JobError{Code: "CANCELED", Message: ctxErr.Error()}
			return append(items, pageOpFailureItem(planned.InputPath, planned.OutputPath, jobErr)), jobErr
		}

		item, jobErr := t.executeCompareOutput(ctx, parsed, options, planned, onProgress)
		items = append(items, item)
		if jobErr != nil {
			if ctxErr := ctx.Err(); ctxErr != nil {
				jobErr = &models.JobError{Code: "CANCELED", Message: ctxErr.Error()}
			}
			return items, jobErr
		}
	}

	return items, nil
}

func (t *PDFCompareTool) executeCompareOutput(
	ctx context.Context,
	parsed compareRequestFields,
	options engine.CompareOptions,
	planned models.PlannedOutput,
	onProgress func(models.JobProgress),
) (models.JobResultItem, *models.JobError) {
	outputPath := strings.TrimSpace(planned.OutputPath)
	if outputPath == "" {
		jobErr := models.NewCanonicalJobError(engine.ErrorCodeCompareOptionInvalid, "the compare plan has no output folder", nil)
		return pageOpFailureItem(planned.InputPath, outputPath, jobErr), jobErr
	}

	destination := filepath.Dir(outputPath)
	stagingDir, stagingErr := os.MkdirTemp(destination, compareTempDirPattern)
	if stagingErr != nil {
		jobErr := models.NewCanonicalJobError(engine.ErrorCodeCompareOutputWriteFailed, "could not prepare the compare output folder", map[string]any{
			"cause": stagingErr.Error(),
		})
		return pageOpFailureItem(planned.InputPath, outputPath, jobErr), jobErr
	}
	published := false
	defer func() {
		if !published {
			_ = os.RemoveAll(stagingDir)
		}
	}()

	var progress func(engine.CompareProgress)
	if onProgress != nil {
		progress = func(update engine.CompareProgress) {
			onProgress(models.JobProgress{
				Current: update.Current,
				Total:   update.Total,
				Stage:   update.Stage,
				Message: update.Message,
			})
		}
	}

	result, compareErr := engine.ComparePDFs(ctx, t.runner, engine.CompareRequest{
		BasePath:    parsed.BasePath,
		RevisedPath: parsed.RevisedPath,
		OutputDir:   stagingDir,
	}, options, progress)
	if compareErr != nil {
		jobErr := mapCompareError(compareErr)
		return pageOpFailureItem(planned.InputPath, outputPath, jobErr), jobErr
	}

	if _, statErr := os.Stat(outputPath); statErr == nil {
		jobErr := models.NewCanonicalJobError(engine.ErrorCodeOutputAlreadyExists, fmt.Sprintf("output folder already exists: %s", filepath.Base(outputPath)), map[string]any{
			"outputPath": outputPath,
		})
		return pageOpFailureItem(planned.InputPath, outputPath, jobErr), jobErr
	} else if !errors.Is(statErr, os.ErrNotExist) {
		jobErr := models.NewCanonicalJobError(engine.ErrorCodeComparePublishFailed, fmt.Sprintf("output folder is not accessible: %s", filepath.Base(outputPath)), map[string]any{
			"cause": statErr.Error(),
		})
		return pageOpFailureItem(planned.InputPath, outputPath, jobErr), jobErr
	}

	if renameErr := os.Rename(stagingDir, outputPath); renameErr != nil {
		jobErr := models.NewCanonicalJobError(engine.ErrorCodeComparePublishFailed, "the compare folder could not be moved into place", map[string]any{
			"reason": boundedCompareReason(renameErr),
		})
		return pageOpFailureItem(planned.InputPath, outputPath, jobErr), jobErr
	}
	published = true

	reportPath := filepath.Join(outputPath, "report.json")
	outputs := make([]string, 0, 1+len(result.DiffFiles))
	outputs = append(outputs, reportPath)
	for _, relative := range result.DiffFiles {
		outputs = append(outputs, filepath.Join(outputPath, filepath.FromSlash(relative)))
	}

	warnings := make([]string, 0)
	for _, page := range result.Report.Pages {
		warnings = append(warnings, page.Warnings...)
	}

	item := models.JobResultItem{
		InputPath:   planned.InputPath,
		OutputPath:  outputPath,
		Outputs:     outputs,
		OutputCount: len(outputs),
		Success:     true,
		Message:     compareSuccessMessage(result.Report),
		Details: map[string]any{
			"outputPath":          outputPath,
			"reportPath":          reportPath,
			"reportSchemaVersion": result.Report.SchemaVersion,
			"mode":                result.Report.Mode,
			"visualDpi":           result.Report.Options.VisualDPI,
			"threshold":           result.Report.Options.Threshold,
			"ignoreWhitespace":    result.Report.Options.IgnoreWhitespace,
			"base":                result.Report.Base,
			"revised":             result.Report.Revised,
			"summary":             result.Report.Summary,
			"pages":               result.Report.Pages,
			"warnings":            warnings,
			"diffImages":          result.Report.Summary.DiffImages,
		},
	}

	return item, nil
}

type compareRequestFields struct {
	Mode        string
	BasePath    string
	RevisedPath string
	OutputDir   string
	Options     engine.CompareOptions
}

func compareReqFields(req models.JobRequest) (compareRequestFields, *models.JobError) {
	mode := strings.TrimSpace(req.Mode)
	if mode != "single" {
		return compareRequestFields{}, pageOpRequestError(engine.ErrorCodeValidation, "mode must be single")
	}
	if len(req.InputPaths) != 2 {
		return compareRequestFields{}, models.NewCanonicalJobError(
			engine.ErrorCodeCompareInputCount,
			"exactly 2 input PDFs are required: original first, revised second",
			map[string]any{"inputCount": len(req.InputPaths)},
		)
	}

	basePath := strings.TrimSpace(req.InputPaths[0])
	revisedPath := strings.TrimSpace(req.InputPaths[1])
	if basePath == "" || revisedPath == "" {
		return compareRequestFields{}, models.NewCanonicalJobError(engine.ErrorCodeCompareInputInvalid, "inputPath is required", nil)
	}

	unknown := make([]string, 0)
	for key := range req.Options {
		switch key {
		case "outputDir", compareOptionMode, compareOptionVisualDPI, compareOptionThreshold, compareOptionIgnoreWhitespace:
		default:
			unknown = append(unknown, key)
		}
	}
	if len(unknown) > 0 {
		sort.Strings(unknown)
		return compareRequestFields{}, models.NewCanonicalJobError(
			engine.ErrorCodeCompareOptionInvalid,
			fmt.Sprintf("unknown option(s): %s", strings.Join(unknown, ", ")),
			map[string]any{"options": unknown},
		)
	}

	options, optionsErr := parseCompareOptions(req.Options)
	if optionsErr != nil {
		return compareRequestFields{}, optionsErr
	}

	outputDir := strings.TrimSpace(req.OutputDir)
	if outputDir == "" {
		outputDir = optionString(req.Options, "outputDir")
	}
	if outputDir != "" {
		outputDir = filepath.Clean(outputDir)
	}

	return compareRequestFields{
		Mode:        mode,
		BasePath:    basePath,
		RevisedPath: revisedPath,
		OutputDir:   outputDir,
		Options:     options,
	}, nil
}

func parseCompareOptions(raw map[string]any) (engine.CompareOptions, *models.JobError) {
	mode := engine.CompareDefaultMode
	if raw != nil {
		if value, exists := raw[compareOptionMode]; exists && value != nil {
			typed, ok := value.(string)
			if !ok {
				return engine.CompareOptions{}, models.NewCanonicalJobError(engine.ErrorCodeCompareModeInvalid, "options.mode must be text, visual or both", nil)
			}
			normalized, modeErr := engine.NormalizeCompareMode(typed)
			if modeErr != nil {
				return engine.CompareOptions{}, mapCompareError(modeErr)
			}
			mode = normalized
		}
	}

	dpi, dpiPresent, dpiErr := pageOpIntOption(raw, compareOptionVisualDPI)
	if dpiErr != nil {
		return engine.CompareOptions{}, models.NewCanonicalJobError(engine.ErrorCodeCompareDPIInvalid, "options.visualDpi must be a whole number", nil)
	}
	if !dpiPresent {
		dpi = engine.CompareDefaultDPI
	}

	threshold, thresholdPresent, thresholdErr := pageOpIntOption(raw, compareOptionThreshold)
	if thresholdErr != nil {
		return engine.CompareOptions{}, models.NewCanonicalJobError(engine.ErrorCodeCompareThresholdInvalid, "options.threshold must be a whole number", nil)
	}
	if !thresholdPresent {
		threshold = engine.CompareDefaultThreshold
	}

	ignoreWhitespace := false
	if raw != nil {
		if value, exists := raw[compareOptionIgnoreWhitespace]; exists && value != nil {
			typed, ok := value.(bool)
			if !ok {
				return engine.CompareOptions{}, models.NewCanonicalJobError(engine.ErrorCodeCompareOptionInvalid, "options.ignoreWhitespace must be true or false", nil)
			}
			ignoreWhitespace = typed
		}
	}

	normalized, normalizeErr := engine.NormalizeCompareOptions(engine.CompareOptions{
		Mode:             mode,
		VisualDPI:        dpi,
		Threshold:        threshold,
		IgnoreWhitespace: ignoreWhitespace,
	})
	if normalizeErr != nil {
		return engine.CompareOptions{}, mapCompareError(normalizeErr)
	}

	return normalized, nil
}

func plannedCompareOptions(effective map[string]any, fallback engine.CompareOptions) engine.CompareOptions {
	resolved := fallback
	if mode := strings.TrimSpace(stringOption(effective, compareOptionMode)); mode != "" {
		if normalized, err := engine.NormalizeCompareMode(mode); err == nil {
			resolved.Mode = normalized
		}
	}
	if dpi, ok := planInt64Option(effective, compareOptionVisualDPI); ok {
		resolved.VisualDPI = int(dpi)
	}
	if threshold, ok := planInt64Option(effective, compareOptionThreshold); ok {
		resolved.Threshold = int(threshold)
	}
	if ignore, ok := planBoolOption(effective, compareOptionIgnoreWhitespace); ok {
		resolved.IgnoreWhitespace = ignore
	}
	normalized, err := engine.NormalizeCompareOptions(resolved)
	if err != nil {
		return fallback
	}

	return normalized
}

func mapCompareError(err error) *models.JobError {
	var compareErr *engine.CompareError
	if !errors.As(err, &compareErr) {
		return &models.JobError{Code: "EXECUTION_ERROR", Message: err.Error()}
	}
	if compareErr.Code == "CANCELED" {
		return &models.JobError{Code: "CANCELED", Message: compareErr.Message}
	}

	return models.NewCanonicalJobError(compareErr.Code, compareErr.Message, compareErr.Details)
}

func compareSuccessMessage(report engine.CompareReport) string {
	summary := report.Summary
	if summary.Identical {
		return fmt.Sprintf("PDFs are identical (%d %s compared)", summary.PagesCompared, pluralizeWord("page", summary.PagesCompared))
	}

	return fmt.Sprintf(
		"Compared %d %s: %d text page(s) differ, %d visual page(s) differ, %d added, %d removed, %d diff image(s)",
		summary.PagesCompared,
		pluralizeWord("page", summary.PagesCompared),
		summary.TextChangedPages,
		summary.VisualChangedPages,
		summary.PagesAdded,
		summary.PagesRemoved,
		summary.DiffImages,
	)
}

func boundedCompareReason(err error) string {
	if err == nil {
		return ""
	}
	reason := strings.Join(strings.Fields(err.Error()), " ")
	if runes := []rune(reason); len(runes) > 200 {
		reason = string(runes[:200]) + "..."
	}

	return reason
}
