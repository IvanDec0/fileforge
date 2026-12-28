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
	// ToolIDPDFPDFA converts PDFs to PDF/A-1b, PDF/A-2b or PDF/A-3b.
	ToolIDPDFPDFA = "tool.pdf.pdfa"

	pdfaOutputSuffix = "_pdfa"

	pdfaOptionProfile = "profile"
)

// PDFATool converts PDF files into archival PDF/A copies with Ghostscript and
// validates the produced file with the conformance engine. Missing Ghostscript
// and non-conformant output are typed failures, never a silent plain-PDF copy.
type PDFATool struct{}

func NewPDFATool() *PDFATool {
	return &PDFATool{}
}

func (t *PDFATool) ID() string {
	return ToolIDPDFPDFA
}

func (t *PDFATool) Capability() string {
	return ToolIDPDFPDFA
}

func (t *PDFATool) Manifest() models.ToolManifest {
	return models.ToolManifest{
		ToolID:           t.ID(),
		Name:             "PDF/A Converter",
		Description:      "Convert PDFs to PDF/A-1b, PDF/A-2b or PDF/A-3b with Ghostscript and validate the result",
		Domain:           "pdf",
		Capability:       t.Capability(),
		Version:          "1.0",
		SupportsSingle:   true,
		SupportsBatch:    true,
		InputExtensions:  []string{"pdf"},
		OutputExtensions: []string{"pdf"},
		RuntimeDeps:      []string{},
		Tags:             []string{"pdf", "pdfa", "archive", "conformance", "ghostscript"},
		ResourceClass:    "cpu",
	}
}

func (t *PDFATool) RuntimeState(_ context.Context) models.ToolRuntimeState {
	return models.ToolRuntimeState{Status: "enabled", Healthy: true}
}

func (t *PDFATool) Validate(ctx context.Context, req models.JobRequest) *models.JobError {
	_, planErr := t.Plan(ctx, req)
	return planErr
}

// Plan resolves one collision-safe <stem>_pdfa.pdf destination per input
// without writing anything. A missing Ghostscript or an unknown profile is a
// typed failure before anything runs.
func (t *PDFATool) Plan(_ context.Context, req models.JobRequest) (models.PlanJobResponse, *models.JobError) {
	plan := models.PlanJobResponse{Outputs: []models.PlannedOutput{}}

	parsed, parseErr := pdfaReqFields(req)
	if parseErr != nil {
		return planFailure(plan, parseErr)
	}
	if missingErr := engine.CheckPDFAGhostscript(); missingErr != nil {
		return planFailure(plan, mapPageOpError(missingErr))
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

		planned := planPageOpFileOutput(inputPath, filepath.Clean(targetDir), pdfaOutputSuffix, used)
		outputs = append(outputs, planned)
		warnings = append(warnings, planned.Warnings...)
	}

	warnings = append(warnings, pdfaPlanWarnings()...)
	plan.Success = true
	plan.Message = pdfaPlanMessage(parsed.Profile, len(outputs))
	plan.Outputs = outputs
	plan.Warnings = warnings
	plan.EffectiveOptions = map[string]any{pdfaOptionProfile: parsed.Profile}

	return plan, nil
}

func pdfaPlanWarnings() []string {
	warnings := []string{
		"PDF/A conversion rewrites the PDF with Ghostscript; interactive forms, comments, JavaScript and some annotations may be dropped.",
	}
	if _, found := engine.VeraPDFPath(); !found {
		warnings = append(warnings, "veraPDF is not installed; the output will be checked with the built-in PDF/A readiness checks only, which are not a certificate.")
	}
	return warnings
}

func pdfaPlanMessage(profile string, count int) string {
	noun := "1 PDF"
	if count != 1 {
		noun = fmt.Sprintf("%d PDFs", count)
	}
	return fmt.Sprintf("Ready to convert %s to %s.", noun, conformanceProfileLabel(profile))
}

func (t *PDFATool) ExecuteSingle(ctx context.Context, req models.JobRequest) (models.JobResultItem, *models.JobError) {
	parsed, parseErr := pdfaReqFields(req)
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
		jobErr = models.NewCanonicalJobError(engine.ErrorCodePDFAExecutionMissingRes, "PDF/A execution returned no result", nil)
	}

	return pageOpFailureItem(parsed.InputPath, pageOpPlannedOutputPath(plan), jobErr), jobErr
}

func (t *PDFATool) ExecuteBatch(ctx context.Context, req models.JobRequest, onProgress func(models.JobProgress)) ([]models.JobResultItem, *models.JobError) {
	parsed, parseErr := pdfaReqFields(req)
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

// ExecutePlan converts exactly the planned outputs. The profile comes from the
// plan's effective values so a retried subset cannot drift from the plan that
// produced it.
func (t *PDFATool) ExecutePlan(ctx context.Context, req models.JobRequest, plan models.PlanJobResponse, onProgress func(models.JobProgress)) ([]models.JobResultItem, *models.JobError) {
	parsed, parseErr := pdfaReqFields(req)
	if parseErr != nil {
		return nil, parseErr
	}
	parsed = plannedPDFAOptions(plan, parsed)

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

		outcome, convertErr := engine.ConvertPDFA(ctx, planned.InputPath, planned.OutputPath, parsed.Profile)
		if convertErr != nil {
			jobErr := mapPageOpError(convertErr)
			item.Success = false
			item.Message = jobErr.Message
			item.Error = jobErr
			itemErrors[i] = jobErr
		} else {
			item.Success = true
			item.Message = pdfaSuccessMessage(outcome)
			item.Outputs = []string{planned.OutputPath}
			item.OutputCount = 1
			item.Details = pdfaDetails(outcome, planned.OutputPath)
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
		return completedPDFBatchItems(items, completed), models.NewCanonicalJobError(engine.ErrorCodePDFAFailed, "batch PDF/A conversion failed", map[string]any{"cause": runErr.Error()})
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
		return items, models.NewCanonicalJobError(engine.ErrorCodePDFAFailed, "one or more files failed in the PDF/A batch", map[string]any{
			"fileErrors": fileErrors,
		})
	}

	return items, nil
}

type pdfaRequestFields struct {
	pageOpRequestFields
	Profile string
}

func pdfaReqFields(req models.JobRequest) (pdfaRequestFields, *models.JobError) {
	base, parseErr := pageOpReqFields(req)
	if parseErr != nil {
		return pdfaRequestFields{}, parseErr
	}

	unknown := make([]string, 0)
	for key := range req.Options {
		if key != "outputDir" && key != pdfaOptionProfile {
			unknown = append(unknown, key)
		}
	}
	if len(unknown) > 0 {
		sort.Strings(unknown)
		return pdfaRequestFields{}, pageOpRequestError(engine.ErrorCodeValidation, fmt.Sprintf("unknown option(s): %s", strings.Join(unknown, ", ")))
	}

	profile := ""
	if req.Options != nil {
		if raw, found := req.Options[pdfaOptionProfile]; found && raw != nil {
			value, ok := raw.(string)
			if !ok {
				return pdfaRequestFields{}, pageOpRequestError(engine.ErrorCodePDFAProfileInvalid, "options.profile must be a string")
			}
			profile = strings.TrimSpace(value)
		}
	}
	normalized, normalizeErr := engine.NormalizePDFAProfile(profile)
	if normalizeErr != nil {
		return pdfaRequestFields{}, mapPageOpError(normalizeErr)
	}

	return pdfaRequestFields{
		pageOpRequestFields: base,
		Profile:             normalized,
	}, nil
}

func plannedPDFAOptions(plan models.PlanJobResponse, parsed pdfaRequestFields) pdfaRequestFields {
	if plan.EffectiveOptions == nil {
		return parsed
	}
	if profile := strings.TrimSpace(optionString(plan.EffectiveOptions, pdfaOptionProfile)); profile != "" {
		if normalized, err := engine.NormalizePDFAProfile(profile); err == nil {
			parsed.Profile = normalized
		}
	}
	return parsed
}

func pdfaDetails(outcome engine.PDFAOutcome, outputPath string) map[string]any {
	return map[string]any{
		"profile":       outcome.Profile,
		"outputPath":    outputPath,
		"mode":          outcome.Report.Mode,
		"authoritative": outcome.Authoritative,
		"ready":         outcome.Ready,
		"pageCount":     outcome.PageCount,
		"sizeBytes":     outcome.SizeBytes,
		"summary": map[string]any{
			"pass":    outcome.Report.Summary.Pass,
			"fail":    outcome.Report.Summary.Fail,
			"warn":    outcome.Report.Summary.Warn,
			"unknown": outcome.Report.Summary.Unknown,
		},
		"checks":      outcome.Report.Checks,
		"failedRules": outcome.Report.FailedRules,
		"warnings":    outcome.Warnings,
	}
}

func pdfaSuccessMessage(outcome engine.PDFAOutcome) string {
	label := conformanceProfileLabel(outcome.Profile)
	if outcome.Authoritative {
		return fmt.Sprintf("%s conversion successful; validated by veraPDF", label)
	}
	return fmt.Sprintf("%s conversion successful; validated with built-in readiness checks (not a certificate)", label)
}
