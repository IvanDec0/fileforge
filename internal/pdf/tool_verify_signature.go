package pdf

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"fileforge-desktop/internal/models"
	"fileforge-desktop/internal/outputplan"
	"fileforge-desktop/internal/pdf/engine"
	"fileforge-desktop/internal/utils"
)

const (
	// ToolIDPDFVerifySignature inspects the digital signatures in a PDF.
	ToolIDPDFVerifySignature = "tool.pdf.verify_signature"

	verifySignatureOutputSuffix = "_signatures"
	verifySignatureOptionTrust  = "trustBundlePath"
)

// VerifySignatureTool writes a JSON signature report next to each input PDF.
// It is read-only: the input PDF is never rewritten. A PDF without signatures
// or with invalid signatures is still a successful inspection whose verdict
// lives in the report and details.
type VerifySignatureTool struct{}

func NewVerifySignatureTool() *VerifySignatureTool {
	return &VerifySignatureTool{}
}

func (t *VerifySignatureTool) ID() string {
	return ToolIDPDFVerifySignature
}

func (t *VerifySignatureTool) Capability() string {
	return ToolIDPDFVerifySignature
}

func (t *VerifySignatureTool) Manifest() models.ToolManifest {
	return models.ToolManifest{
		ToolID:           t.ID(),
		Name:             "PDF Verify Signature",
		Description:      "Inspect PDF signatures: signer, validity, document coverage, warnings and optional trust bundle",
		Domain:           "pdf",
		Capability:       t.Capability(),
		Version:          "1.0",
		SupportsSingle:   true,
		SupportsBatch:    true,
		InputExtensions:  []string{"pdf"},
		OutputExtensions: []string{"json"},
		RuntimeDeps:      []string{},
		Tags:             []string{"pdf", "signature", "verify", "pades", "certificate"},
		ResourceClass:    "cpu",
	}
}

func (t *VerifySignatureTool) RuntimeState(_ context.Context) models.ToolRuntimeState {
	return models.ToolRuntimeState{Status: "enabled", Healthy: true}
}

func (t *VerifySignatureTool) Validate(ctx context.Context, req models.JobRequest) *models.JobError {
	_, planErr := t.Plan(ctx, req)
	return planErr
}

// Plan resolves one collision-safe <stem>_signatures.json per input. An
// unreadable or malformed trust bundle is a typed error before anything runs.
func (t *VerifySignatureTool) Plan(_ context.Context, req models.JobRequest) (models.PlanJobResponse, *models.JobError) {
	plan := models.PlanJobResponse{Outputs: []models.PlannedOutput{}}

	parsed, parseErr := verifySignatureReqFields(req)
	if parseErr != nil {
		return planFailure(plan, parseErr)
	}
	if parsed.Options.TrustBundlePath != "" {
		if _, _, bundleErr := engine.LoadTrustBundle(parsed.Options.TrustBundlePath); bundleErr != nil {
			return planFailure(plan, mapPageOpError(bundleErr))
		}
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

		planned := planVerifySignatureOutput(inputPath, filepath.Clean(targetDir), used)
		outputs = append(outputs, planned)
		warnings = append(warnings, planned.Warnings...)
	}

	plan.Success = true
	plan.Message = verifySignaturePlanMessage(len(outputs))
	plan.Outputs = outputs
	plan.Warnings = warnings
	plan.EffectiveOptions = map[string]any{
		verifySignatureOptionTrust: parsed.Options.TrustBundlePath,
	}

	return plan, nil
}

func planVerifySignatureOutput(inputPath, dir string, used map[string]struct{}) models.PlannedOutput {
	planned := models.PlannedOutput{
		InputPath:   inputPath,
		OutputKind:  pageOpOutputKindFile,
		OutputCount: 1,
	}

	stem := strings.TrimSpace(strings.TrimSuffix(filepath.Base(inputPath), filepath.Ext(inputPath)))
	if stem == "" {
		stem = "document"
	}
	base := stem + verifySignatureOutputSuffix
	outputPath, adjusted := outputplan.UniqueFilePath(dir, base, "json", used)
	planned.OutputPath = outputPath
	if adjusted {
		planned.Adjusted = true
		planned.Warnings = append(planned.Warnings, fmt.Sprintf("%s.json already exists. Saving as %s.", base, filepath.Base(outputPath)))
	}

	return planned
}

func (t *VerifySignatureTool) ExecuteSingle(ctx context.Context, req models.JobRequest) (models.JobResultItem, *models.JobError) {
	parsed, parseErr := verifySignatureReqFields(req)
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
		jobErr = models.NewCanonicalJobError(engine.ErrorCodeVerifyExecutionMissing, "signature verification returned no result", nil)
	}

	return pageOpFailureItem(parsed.InputPath, pageOpPlannedOutputPath(plan), jobErr), jobErr
}

func (t *VerifySignatureTool) ExecuteBatch(ctx context.Context, req models.JobRequest, onProgress func(models.JobProgress)) ([]models.JobResultItem, *models.JobError) {
	parsed, parseErr := verifySignatureReqFields(req)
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

// ExecutePlan inspects exactly the planned outputs. A PDF without signatures
// or with invalid signatures is still a successful inspection: item.Success
// reports whether the report was produced.
func (t *VerifySignatureTool) ExecutePlan(ctx context.Context, req models.JobRequest, plan models.PlanJobResponse, onProgress func(models.JobProgress)) ([]models.JobResultItem, *models.JobError) {
	parsed, parseErr := verifySignatureReqFields(req)
	if parseErr != nil {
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

		report, analyzeErr := engine.AnalyzeSignatures(ctx, planned.InputPath, parsed.Options)
		if analyzeErr != nil {
			jobErr := mapPageOpError(analyzeErr)
			item.Success = false
			item.Message = jobErr.Message
			item.Error = jobErr
			itemErrors[i] = jobErr
		} else if writeErr := engine.WriteVerifySignatureReport(planned.OutputPath, report); writeErr != nil {
			jobErr := mapPageOpError(writeErr)
			item.Success = false
			item.Message = jobErr.Message
			item.Error = jobErr
			itemErrors[i] = jobErr
		} else if verifyErr := engine.VerifyVerifySignatureReport(planned.OutputPath, report.FileName); verifyErr != nil {
			_ = os.Remove(planned.OutputPath)
			jobErr := mapPageOpError(verifyErr)
			item.Success = false
			item.Message = jobErr.Message
			item.Error = jobErr
			itemErrors[i] = jobErr
		} else {
			item.Success = true
			item.Message = verifySignatureSuccessMessage(report)
			item.Outputs = []string{planned.OutputPath}
			item.OutputCount = 1
			item.Details = verifySignatureDetails(report, planned.OutputPath)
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
		return completedPDFBatchItems(items, completed), models.NewCanonicalJobError(engine.ErrorCodeVerifyFailed, "batch signature verification failed", map[string]any{"cause": runErr.Error()})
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
		return items, models.NewCanonicalJobError(engine.ErrorCodeVerifyFailed, "one or more files failed in the signature verification batch", map[string]any{
			"fileErrors": fileErrors,
		})
	}

	return items, nil
}

type verifySignatureRequestFields struct {
	pageOpRequestFields
	Options engine.VerifySignatureOptions
}

func verifySignatureReqFields(req models.JobRequest) (verifySignatureRequestFields, *models.JobError) {
	base, parseErr := pageOpReqFields(req)
	if parseErr != nil {
		return verifySignatureRequestFields{}, parseErr
	}

	unknown := make([]string, 0)
	for key := range req.Options {
		if key != "outputDir" && key != verifySignatureOptionTrust {
			unknown = append(unknown, key)
		}
	}
	if len(unknown) > 0 {
		sort.Strings(unknown)
		return verifySignatureRequestFields{}, pageOpRequestError(engine.ErrorCodeVerifyInvalidOptions, fmt.Sprintf("unknown option(s): %s", strings.Join(unknown, ", ")))
	}

	trustPath := ""
	if req.Options != nil {
		if raw, found := req.Options[verifySignatureOptionTrust]; found && raw != nil {
			value, ok := raw.(string)
			if !ok {
				return verifySignatureRequestFields{}, pageOpRequestError(engine.ErrorCodeVerifyInvalidOptions, "options.trustBundlePath must be a string")
			}
			trustPath = strings.TrimSpace(value)
		}
	}
	opts := engine.VerifySignatureOptions{TrustBundlePath: trustPath}
	if optionErr := engine.ValidateVerifySignatureOptions(opts); optionErr != nil {
		return verifySignatureRequestFields{}, mapPageOpError(optionErr)
	}

	return verifySignatureRequestFields{
		pageOpRequestFields: base,
		Options:             opts,
	}, nil
}

func verifySignatureDetails(report engine.VerifySignatureReport, outputPath string) map[string]any {
	details := map[string]any{
		"fileName":           report.FileName,
		"outputPath":         outputPath,
		"reportPath":         outputPath,
		"trustBundleUsed":    report.TrustBundleUsed,
		"signatureCount":     report.SignatureCount,
		"allSignaturesValid": report.AllSignaturesValid,
		"summary":            report.Summary,
		"signatures":         report.Signatures,
	}
	if report.Message != "" {
		details["message"] = report.Message
	}

	return details
}

func verifySignaturePlanMessage(count int) string {
	noun := "1 PDF"
	if count != 1 {
		noun = fmt.Sprintf("%d PDFs", count)
	}

	return fmt.Sprintf("Ready to inspect signatures in %s.", noun)
}

func verifySignatureSuccessMessage(report engine.VerifySignatureReport) string {
	if report.SignatureCount == 0 {
		return "No signatures found"
	}
	if report.AllSignaturesValid {
		if report.SignatureCount == 1 {
			return "1 signature valid"
		}
		return fmt.Sprintf("%d signatures valid", report.SignatureCount)
	}

	return fmt.Sprintf("%d signature(s) found; %d valid, %d invalid", report.SignatureCount, report.Summary.Valid, report.Summary.Invalid)
}
