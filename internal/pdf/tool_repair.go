package pdf

import (
	"context"
	"fmt"
	"path/filepath"
	"sort"
	"strings"

	"fileforge-desktop/internal/models"
	"fileforge-desktop/internal/outputplan"
	"fileforge-desktop/internal/pdf/engine"
	"fileforge-desktop/internal/utils"
)

const (
	// ToolIDPDFRepair recovers damaged PDFs into a new copy.
	ToolIDPDFRepair = "tool.pdf.repair"

	repairOutputSuffix = "_repaired"
)

// RepairTool recovers damaged PDFs with go-pdfgen's hardened repair parser,
// falling back to Ghostscript pdfwrite only when the native repair fails. The
// input is never modified and recovery details are reported per item.
type RepairTool struct{}

func NewRepairTool() *RepairTool {
	return &RepairTool{}
}

func (t *RepairTool) ID() string {
	return ToolIDPDFRepair
}

func (t *RepairTool) Capability() string {
	return ToolIDPDFRepair
}

func (t *RepairTool) Manifest() models.ToolManifest {
	return models.ToolManifest{
		ToolID:           t.ID(),
		Name:             "PDF Repair",
		Description:      "Recover damaged PDFs and report the recovered pages and warnings",
		Domain:           "pdf",
		Capability:       t.Capability(),
		Version:          "1.0",
		SupportsSingle:   true,
		SupportsBatch:    true,
		InputExtensions:  []string{"pdf"},
		OutputExtensions: []string{"pdf"},
		RuntimeDeps:      []string{},
		Tags:             []string{"pdf", "repair", "recover", "damaged"},
		ResourceClass:    "cpu",
	}
}

func (t *RepairTool) RuntimeState(_ context.Context) models.ToolRuntimeState {
	return models.ToolRuntimeState{Status: "enabled", Healthy: true}
}

func (t *RepairTool) Validate(ctx context.Context, req models.JobRequest) *models.JobError {
	_, planErr := t.Plan(ctx, req)
	return planErr
}

// Plan resolves one collision-safe <stem>_repaired.pdf destination per input
// without opening the PDF, so a damaged input remains plannable.
func (t *RepairTool) Plan(_ context.Context, req models.JobRequest) (models.PlanJobResponse, *models.JobError) {
	plan := models.PlanJobResponse{Outputs: []models.PlannedOutput{}}

	parsed, parseErr := repairReqFields(req)
	if parseErr != nil {
		return planFailure(plan, parseErr)
	}

	for _, inputPath := range parsed.InputPaths {
		if inputErr := engine.ValidatePageOpInput(inputPath); inputErr != nil {
			return planFailure(plan, mapPageOpError(inputErr))
		}
	}

	if parsed.OutputDir != "" {
		if destErr := engine.ValidatePageOpDestination(parsed.OutputDir); destErr != nil {
			return planFailure(plan, mapPageOpError(destErr))
		}
	}

	used := make(map[string]struct{}, len(parsed.InputPaths))
	for _, inputPath := range parsed.InputPaths {
		outputplan.MarkUsed(used, inputPath)
	}

	outputs := make([]models.PlannedOutput, 0, len(parsed.InputPaths))
	warnings := make([]string, 0)
	for _, inputPath := range parsed.InputPaths {
		targetDir := parsed.OutputDir
		if targetDir == "" {
			targetDir = filepath.Dir(inputPath)
		}

		planned := planPageOpFileOutput(inputPath, filepath.Clean(targetDir), repairOutputSuffix, used)
		outputs = append(outputs, planned)
		warnings = append(warnings, planned.Warnings...)
	}
	if !engine.GhostscriptLookPath() {
		warnings = append(warnings, "Ghostscript is not available; files that the built-in repair cannot recover will fail instead of using the pdfwrite fallback.")
	}

	plan.Success = true
	plan.Message = repairPlanMessage(len(outputs))
	plan.Outputs = outputs
	plan.Warnings = warnings
	plan.EffectiveOptions = map[string]any{}

	return plan, nil
}

func repairPlanMessage(count int) string {
	noun := "1 PDF"
	if count != 1 {
		noun = fmt.Sprintf("%d PDFs", count)
	}
	return fmt.Sprintf("Ready to repair %s. Damaged inputs are copied only when already readable.", noun)
}

func (t *RepairTool) ExecuteSingle(ctx context.Context, req models.JobRequest) (models.JobResultItem, *models.JobError) {
	parsed, parseErr := repairReqFields(req)
	if parseErr != nil {
		return pageOpFailureItem(firstInputPath(req.InputPaths), "", parseErr), parseErr
	}
	if parsed.Mode != "single" {
		jobErr := pageOpRequestError(engine.ErrorCodeValidation, "mode must be single")
		return pageOpFailureItem(parsed.InputPath, "", jobErr), jobErr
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
		jobErr = models.NewCanonicalJobError(engine.ErrorCodeRepairExecutionMissing, "repair execution returned no result", nil)
	}

	return pageOpFailureItem(parsed.InputPath, pageOpPlannedOutputPath(plan), jobErr), jobErr
}

func (t *RepairTool) ExecuteBatch(ctx context.Context, req models.JobRequest, onProgress func(models.JobProgress)) ([]models.JobResultItem, *models.JobError) {
	parsed, parseErr := repairReqFields(req)
	if parseErr != nil {
		return nil, parseErr
	}
	if parsed.Mode != "batch" {
		return nil, pageOpRequestError(engine.ErrorCodeValidation, "mode must be batch")
	}

	plan, planErr := t.Plan(ctx, req)
	if planErr != nil {
		return nil, planErr
	}

	return t.ExecutePlan(ctx, req, plan, onProgress)
}

// ExecutePlan repairs exactly the planned outputs, keeping plan order.
func (t *RepairTool) ExecutePlan(ctx context.Context, req models.JobRequest, plan models.PlanJobResponse, onProgress func(models.JobProgress)) ([]models.JobResultItem, *models.JobError) {
	if _, parseErr := repairReqFields(req); parseErr != nil {
		return nil, parseErr
	}

	items := make([]models.JobResultItem, len(plan.Outputs))
	itemErrors := make([]*models.JobError, len(plan.Outputs))
	completed := make([]bool, len(plan.Outputs))
	progress := newPDFBatchProgress(len(plan.Outputs), onProgress)

	runErr := utils.ParallelForIndex(ctx, len(plan.Outputs), pdfBatchWorkerCount(), func(ctx context.Context, i int) error {
		planned := plan.Outputs[i]
		item := models.JobResultItem{
			InputPath:  planned.InputPath,
			OutputPath: planned.OutputPath,
		}

		outcome, repairErr := engine.RepairPDF(ctx, planned.InputPath, planned.OutputPath)
		if repairErr != nil {
			jobErr := mapPageOpError(repairErr)
			item.Success = false
			item.Message = jobErr.Message
			item.Error = jobErr
			itemErrors[i] = jobErr
		} else {
			item.Success = true
			item.Message = repairSuccessMessage(outcome)
			item.Outputs = []string{planned.OutputPath}
			item.OutputCount = 1
			item.Details = repairDetails(outcome, planned.OutputPath)
		}

		items[i] = item
		completed[i] = true
		progress.itemCompleted()

		return nil
	})

	if runErr != nil {
		if ctx.Err() != nil {
			return completedPDFBatchItems(items, completed), &models.JobError{Code: "CANCELED", Message: ctx.Err().Error()}
		}
		return completedPDFBatchItems(items, completed), models.NewCanonicalJobError(engine.ErrorCodeRepairFailed, "batch PDF repair failed", map[string]any{"cause": runErr.Error()})
	}

	fileErrors := make([]map[string]any, 0)
	for i, jobErr := range itemErrors {
		if jobErr == nil {
			continue
		}
		fileErrors = append(fileErrors, map[string]any{
			"path":    plan.Outputs[i].InputPath,
			"code":    jobErr.DetailCode,
			"message": jobErr.Message,
		})
	}
	if len(fileErrors) > 0 {
		return items, models.NewCanonicalJobError(engine.ErrorCodeRepairFailed, "one or more files failed in the PDF repair batch", map[string]any{
			"fileErrors": fileErrors,
		})
	}

	return items, nil
}

func repairReqFields(req models.JobRequest) (pageOpRequestFields, *models.JobError) {
	base, parseErr := pageOpReqFields(req)
	if parseErr != nil {
		return pageOpRequestFields{}, parseErr
	}
	unknown := make([]string, 0)
	for key := range req.Options {
		if key != "outputDir" {
			unknown = append(unknown, key)
		}
	}
	if len(unknown) > 0 {
		sort.Strings(unknown)
		return pageOpRequestFields{}, pageOpRequestError(engine.ErrorCodeValidation, fmt.Sprintf("unknown option(s): %s; this tool reads no options", strings.Join(unknown, ", ")))
	}
	return base, nil
}

func repairDetails(outcome engine.RepairOutcome, outputPath string) map[string]any {
	warnings := outcome.Warnings
	if warnings == nil {
		warnings = []string{}
	}
	repairWarnings := make([]map[string]any, 0, len(outcome.Report.Warnings))
	for _, warning := range outcome.Report.Warnings {
		repairWarnings = append(repairWarnings, map[string]any{
			"code":    string(warning.Code),
			"message": warning.Message,
		})
	}
	details := map[string]any{
		"strategy":           outcome.Strategy,
		"repaired":           outcome.Repaired,
		"fallbackUsed":       outcome.FallbackUsed,
		"pageCount":          outcome.PageCount,
		"sizeBytes":          outcome.SizeBytes,
		"outputPath":         outputPath,
		"reportRepaired":     outcome.Report.Repaired,
		"objectsRecovered":   outcome.Report.ObjectsRecovered,
		"objectsSkipped":     outcome.Report.ObjectsSkipped,
		"compressedObjects":  outcome.Report.CompressedObjects,
		"streamLengthsFixed": outcome.Report.StreamLengthsFixed,
		"pagesRecovered":     outcome.Report.PagesRecovered,
		"warnings":           warnings,
		"repairWarnings":     repairWarnings,
	}
	if outcome.LibraryError != "" {
		details["libraryError"] = outcome.LibraryError
	}
	return details
}

func repairSuccessMessage(outcome engine.RepairOutcome) string {
	switch outcome.Strategy {
	case engine.RepairStrategyCopy:
		return "PDF was already readable; copy saved"
	case engine.RepairStrategyGhostscript:
		return fmt.Sprintf("PDF recovered with Ghostscript rewrite fallback (%d page(s))", outcome.PageCount)
	default:
		return fmt.Sprintf("PDF repaired (%d page(s) recovered)", outcome.PageCount)
	}
}
