package pdf

import (
	"context"
	"encoding/json"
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
	// ToolIDPDFPageLabels sets or clears the PDF catalog page labels.
	ToolIDPDFPageLabels = "tool.pdf.page_labels"

	pageLabelsOutputSuffix = "_labels"

	pageLabelsOptionMode   = "mode"
	pageLabelsOptionRanges = "ranges"
)

// PageLabelsTool sets or clears the catalog /PageLabels number tree so PDF
// viewers show custom page numbering (front matter roman numerals, prefixes,
// starting numbers). It writes a verified `<stem>_labels.pdf` copy and never
// modifies the input or overwrites an existing output. It is a single-job tool.
type PageLabelsTool struct{}

func NewPageLabelsTool() *PageLabelsTool {
	return &PageLabelsTool{}
}

func (t *PageLabelsTool) ID() string {
	return ToolIDPDFPageLabels
}

func (t *PageLabelsTool) Capability() string {
	return ToolIDPDFPageLabels
}

func (t *PageLabelsTool) Manifest() models.ToolManifest {
	return models.ToolManifest{
		ToolID:           t.ID(),
		Name:             "PDF Page Labels",
		Description:      "Set or clear PDF page labels (roman/alpha/decimal numbering, prefixes and start numbers)",
		Domain:           "pdf",
		Capability:       t.Capability(),
		Version:          "1.0",
		SupportsSingle:   true,
		SupportsBatch:    false,
		InputExtensions:  []string{"pdf"},
		OutputExtensions: []string{"pdf"},
		RuntimeDeps:      []string{},
		Tags:             []string{"pdf", "labels", "page-labels", "numbering", "roman"},
		ResourceClass:    "cpu",
		MaxWorkers:       1,
	}
}

func (t *PageLabelsTool) RuntimeState(_ context.Context) models.ToolRuntimeState {
	return models.ToolRuntimeState{Status: "enabled", Healthy: true}
}

func (t *PageLabelsTool) Validate(ctx context.Context, req models.JobRequest) *models.JobError {
	_, planErr := t.Plan(ctx, req)
	return planErr
}

// Plan validates the mode, range JSON, page bounds, encrypted input and output
// folder, then resolves one collision-safe `<stem>_labels.pdf` destination
// without writing anything.
func (t *PageLabelsTool) Plan(_ context.Context, req models.JobRequest) (models.PlanJobResponse, *models.JobError) {
	plan := models.PlanJobResponse{Outputs: []models.PlannedOutput{}}

	parsed, parseErr := pageLabelsReqFields(req)
	if parseErr != nil {
		return planFailure(plan, parseErr)
	}

	pageCount, inputErr := engine.InspectPageLabelsInput(parsed.InputPath)
	if inputErr != nil {
		return planFailure(plan, mapPageLabelsError(inputErr))
	}
	if boundsErr := engine.ValidatePageLabelsPageBounds(parsed.Plan, pageCount); boundsErr != nil {
		return planFailure(plan, mapPageLabelsError(boundsErr))
	}

	targetDir := parsed.OutputDir
	if targetDir == "" {
		targetDir = filepath.Dir(parsed.InputPath)
	}
	targetDir = filepath.Clean(targetDir)
	if dirErr := validatePageLabelsOutputDir(targetDir); dirErr != nil {
		return planFailure(plan, dirErr)
	}

	used := map[string]struct{}{}
	outputplan.MarkUsed(used, parsed.InputPath)
	planned := planPageOpFileOutput(parsed.InputPath, targetDir, pageLabelsOutputSuffix, used)

	warnings := make([]string, 0, 2)
	warnings = append(warnings, planned.Warnings...)
	warnings = append(warnings, "Page labels change only the page numbers viewers display; page content, bookmarks and links are not modified.")

	plan.Success = true
	plan.Message = pageLabelsPlanMessage(parsed.Plan)
	plan.Outputs = []models.PlannedOutput{planned}
	plan.Warnings = warnings
	plan.EffectiveOptions = pageLabelsEffectiveOptions(parsed.Plan)

	return plan, nil
}

func validatePageLabelsOutputDir(outputDir string) *models.JobError {
	info, statErr := os.Stat(outputDir)
	if statErr != nil {
		if errors.Is(statErr, os.ErrNotExist) {
			return models.NewCanonicalJobError(
				engine.ErrorCodePageLabelsOutputDirInvalid,
				fmt.Sprintf("The output folder does not exist: %s", outputDir),
				map[string]any{"outputDir": outputDir},
			)
		}
		return models.NewCanonicalJobError(
			engine.ErrorCodePageLabelsOutputDirInvalid,
			fmt.Sprintf("The output folder cannot be used: %s", outputDir),
			map[string]any{"outputDir": outputDir},
		)
	}
	if !info.IsDir() {
		return models.NewCanonicalJobError(
			engine.ErrorCodePageLabelsOutputDirInvalid,
			fmt.Sprintf("%s is not a folder.", outputDir),
			map[string]any{"outputDir": outputDir},
		)
	}

	return nil
}

func pageLabelsPlanMessage(plan engine.PageLabelsPlan) string {
	if plan.Mode == engine.PageLabelsModeClear {
		return "Ready to clear page labels on 1 PDF."
	}

	return fmt.Sprintf("Ready to set %d page label range(s) on 1 PDF.", len(plan.Ranges))
}

func (t *PageLabelsTool) ExecuteSingle(ctx context.Context, req models.JobRequest) (models.JobResultItem, *models.JobError) {
	parsed, parseErr := pageLabelsReqFields(req)
	if parseErr != nil {
		return pageOpFailureItem(firstInputPath(req.InputPaths), "", parseErr), parseErr
	}

	plan, planErr := t.Plan(ctx, req)
	if planErr != nil {
		return pageOpFailureItem(parsed.InputPath, pageOpPlannedOutputPath(plan), planErr), planErr
	}

	items, execErr := t.ExecutePlan(ctx, req, plan, nil)
	if len(items) > 0 {
		if !items[0].Success && items[0].Error != nil {
			return items[0], items[0].Error
		}
		return items[0], execErr
	}

	jobErr := execErr
	if jobErr == nil {
		jobErr = models.NewCanonicalJobError(engine.ErrorCodePageLabelsExecutionMissingRes, "page labels execution returned no result", nil)
	}

	return pageOpFailureItem(parsed.InputPath, pageOpPlannedOutputPath(plan), jobErr), jobErr
}

// ExecutePlan updates exactly the planned output. The options recorded in the
// plan's effective values win so a retried subset cannot drift from planning.
func (t *PageLabelsTool) ExecutePlan(ctx context.Context, req models.JobRequest, plan models.PlanJobResponse, onProgress func(models.JobProgress)) ([]models.JobResultItem, *models.JobError) {
	parsed, parseErr := pageLabelsReqFields(req)
	if parseErr != nil {
		return nil, parseErr
	}
	options := plannedPageLabelsOptions(plan.EffectiveOptions, parsed.Options)

	if len(plan.Outputs) == 0 {
		jobErr := models.NewCanonicalJobError(engine.ErrorCodePageLabelsExecutionMissingRes, "the page labels plan resolved no output", nil)
		return nil, jobErr
	}

	items := make([]models.JobResultItem, 0, len(plan.Outputs))
	for _, planned := range plan.Outputs {
		if ctxErr := ctx.Err(); ctxErr != nil {
			jobErr := &models.JobError{Code: "CANCELED", Message: ctxErr.Error()}
			return append(items, pageOpFailureItem(planned.InputPath, planned.OutputPath, jobErr)), jobErr
		}

		outcome, updateErr := engine.UpdatePageLabels(ctx, planned.InputPath, planned.OutputPath, options)
		if updateErr != nil {
			jobErr := mapPageLabelsError(updateErr)
			if ctxErr := ctx.Err(); ctxErr != nil {
				jobErr = &models.JobError{Code: "CANCELED", Message: ctxErr.Error()}
			}
			item := pageOpFailureItem(planned.InputPath, planned.OutputPath, jobErr)
			items = append(items, item)
			return items, jobErr
		}

		item := models.JobResultItem{
			InputPath:   planned.InputPath,
			OutputPath:  planned.OutputPath,
			Outputs:     []string{planned.OutputPath},
			OutputCount: 1,
			Success:     true,
			Message:     pageLabelsSuccessMessage(outcome),
			Details: map[string]any{
				"outputPath": planned.OutputPath,
				"mode":       outcome.Mode,
				"pageCount":  outcome.PageCount,
				"rangeCount": outcome.RangeCount,
				"ranges":     outcome.Ranges,
				"sizeBytes":  outcome.SizeBytes,
			},
		}
		items = append(items, item)
		if onProgress != nil {
			onProgress(models.JobProgress{Current: 1, Total: 1, Stage: models.JobStatusSuccess, Message: item.Message})
		}
	}

	return items, nil
}

func pageLabelsSuccessMessage(outcome engine.PageLabelsOutcome) string {
	if outcome.Mode == engine.PageLabelsModeClear {
		return fmt.Sprintf("Page labels cleared on %d page(s).", outcome.PageCount)
	}

	return fmt.Sprintf("Page labels set: %d range(s) across %d page(s).", outcome.RangeCount, outcome.PageCount)
}

type pageLabelsRequestFields struct {
	InputPath string
	OutputDir string
	Options   engine.PageLabelsOptions
	Plan      engine.PageLabelsPlan
}

func pageLabelsReqFields(req models.JobRequest) (pageLabelsRequestFields, *models.JobError) {
	mode := strings.TrimSpace(req.Mode)
	if mode != "single" {
		return pageLabelsRequestFields{}, models.NewCanonicalJobError(engine.ErrorCodePageLabelsInvalidOptions, "mode must be single", nil)
	}
	if len(req.InputPaths) != 1 {
		return pageLabelsRequestFields{}, models.NewCanonicalJobError(
			engine.ErrorCodePageLabelsInvalidInput,
			"exactly 1 input PDF is required",
			map[string]any{"inputCount": len(req.InputPaths)},
		)
	}

	inputPath := strings.TrimSpace(req.InputPaths[0])
	if inputPath == "" {
		return pageLabelsRequestFields{}, models.NewCanonicalJobError(engine.ErrorCodePageLabelsInvalidInput, "inputPath is required", nil)
	}

	unknown := make([]string, 0)
	for key := range req.Options {
		if key != "outputDir" && key != pageLabelsOptionMode && key != pageLabelsOptionRanges {
			unknown = append(unknown, key)
		}
	}
	if len(unknown) > 0 {
		sort.Strings(unknown)
		return pageLabelsRequestFields{}, models.NewCanonicalJobError(
			engine.ErrorCodePageLabelsInvalidOptions,
			fmt.Sprintf("unknown option(s): %s", strings.Join(unknown, ", ")),
			map[string]any{"options": unknown},
		)
	}

	optionMode := ""
	if raw, found := req.Options[pageLabelsOptionMode]; found && raw != nil {
		value, ok := raw.(string)
		if !ok {
			return pageLabelsRequestFields{}, models.NewCanonicalJobError(engine.ErrorCodePageLabelsInvalidOptions, "options.mode must be set or clear", nil)
		}
		optionMode = value
	}
	optionRanges := ""
	if raw, found := req.Options[pageLabelsOptionRanges]; found && raw != nil {
		value, ok := raw.(string)
		if !ok {
			return pageLabelsRequestFields{}, models.NewCanonicalJobError(engine.ErrorCodePageLabelsInvalidOptions, "options.ranges must be a JSON array string", nil)
		}
		optionRanges = value
	}

	options := engine.PageLabelsOptions{Mode: optionMode, Ranges: optionRanges}
	parsedPlan, planErr := engine.ParsePageLabelsOptions(options)
	if planErr != nil {
		return pageLabelsRequestFields{}, mapPageLabelsError(planErr)
	}

	outputDir := strings.TrimSpace(req.OutputDir)
	if outputDir == "" {
		outputDir = optionString(req.Options, "outputDir")
	}
	if outputDir != "" {
		outputDir = filepath.Clean(outputDir)
	}

	return pageLabelsRequestFields{
		InputPath: inputPath,
		OutputDir: outputDir,
		Options:   engine.PageLabelsOptions{Mode: parsedPlan.Mode, Ranges: canonicalPageLabelsRanges(parsedPlan)},
		Plan:      parsedPlan,
	}, nil
}

func canonicalPageLabelsRanges(plan engine.PageLabelsPlan) string {
	if plan.Mode != engine.PageLabelsModeSet {
		return ""
	}
	payload, err := json.Marshal(plan.Ranges)
	if err != nil {
		return ""
	}

	return string(payload)
}

func pageLabelsEffectiveOptions(plan engine.PageLabelsPlan) map[string]any {
	return map[string]any{
		pageLabelsOptionMode:   plan.Mode,
		pageLabelsOptionRanges: canonicalPageLabelsRanges(plan),
	}
}

func plannedPageLabelsOptions(effective map[string]any, fallback engine.PageLabelsOptions) engine.PageLabelsOptions {
	resolved := fallback
	if effective == nil {
		return resolved
	}
	if mode := strings.TrimSpace(optionString(effective, pageLabelsOptionMode)); mode != "" {
		resolved.Mode = mode
	}
	if raw, found := effective[pageLabelsOptionRanges]; found {
		if ranges, ok := raw.(string); ok {
			resolved.Ranges = ranges
		}
	}

	return resolved
}

func mapPageLabelsError(err error) *models.JobError {
	var labelsErr *engine.PageLabelsError
	if !errors.As(err, &labelsErr) {
		return &models.JobError{Code: "EXECUTION_ERROR", Message: err.Error()}
	}
	if labelsErr.Code == "CANCELED" {
		return &models.JobError{Code: "CANCELED", Message: labelsErr.Message}
	}

	return models.NewCanonicalJobError(labelsErr.Code, labelsErr.Message, labelsErr.Details)
}
