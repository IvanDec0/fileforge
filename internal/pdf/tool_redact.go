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
	// ToolIDPDFRedact permanently removes targeted PDF content into a new copy.
	ToolIDPDFRedact = "tool.pdf.redact"

	redactOutputSuffix = "_redacted"

	redactOptionTerms                        = "terms"
	redactOptionUseRegex                     = "useRegex"
	redactOptionRegions                      = "regions"
	redactOptionPages                        = "pages"
	redactOptionStripHiddenLayers            = "stripHiddenLayers"
	redactOptionRemoveUnsupportedImages      = "removeUnsupportedImages"
	redactOptionRemoveUnsupportedInlineImage = "removeUnsupportedInlineImages"
)

// RedactTool removes terms, regex matches and page regions from PDF copies with
// go-pdfgen's verified content-level redaction engine. Metadata, annotations,
// forms, attachments, JavaScript and thumbnails are removed from the copy; the
// input is never modified and an existing output is never overwritten.
type RedactTool struct{}

func NewRedactTool() *RedactTool {
	return &RedactTool{}
}

func (t *RedactTool) ID() string {
	return ToolIDPDFRedact
}

func (t *RedactTool) Capability() string {
	return ToolIDPDFRedact
}

func (t *RedactTool) Manifest() models.ToolManifest {
	return models.ToolManifest{
		ToolID:           t.ID(),
		Name:             "PDF Redact",
		Description:      "Permanently remove terms, regex matches and page regions from PDF copies with verified redaction and preview",
		Domain:           "pdf",
		Capability:       t.Capability(),
		Version:          "1.0",
		SupportsSingle:   true,
		SupportsBatch:    true,
		InputExtensions:  []string{"pdf"},
		OutputExtensions: []string{"pdf"},
		RuntimeDeps:      []string{},
		Tags:             []string{"pdf", "redact", "redaction", "privacy", "sanitize", "blackout", "remove"},
		ResourceClass:    "cpu",
	}
}

func (t *RedactTool) RuntimeState(_ context.Context) models.ToolRuntimeState {
	return models.ToolRuntimeState{Status: "enabled", Healthy: true}
}

func (t *RedactTool) Validate(ctx context.Context, req models.JobRequest) *models.JobError {
	_, planErr := t.Plan(ctx, req)
	return planErr
}

// Plan validates the options and resolves one collision-safe
// <stem>_redacted.pdf destination per input without opening the PDFs, so
// content-level failures (encrypted, unsupported, no matches) stay per item in
// a batch.
func (t *RedactTool) Plan(_ context.Context, req models.JobRequest) (models.PlanJobResponse, *models.JobError) {
	plan := models.PlanJobResponse{Outputs: []models.PlannedOutput{}}

	parsed, parseErr := redactReqFields(req)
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
		planned := planPageOpFileOutput(inputPath, filepath.Clean(targetDir), redactOutputSuffix, used)
		outputs = append(outputs, planned)
		warnings = append(warnings, planned.Warnings...)
	}
	warnings = append(warnings, "Redaction is irreversible on the new <name>_redacted.pdf copy; the input PDF is untouched. The copy also loses metadata, annotations, forms, attachments, JavaScript and thumbnails. Raster text is not OCR'd, and Type3, vertical or encrypted PDFs fail closed.")

	plan.Success = true
	plan.Message = redactPlanMessage(len(outputs))
	plan.Outputs = outputs
	plan.Warnings = warnings
	plan.EffectiveOptions = redactEffectiveOptions(parsed.Options)

	return plan, nil
}

func redactPlanMessage(count int) string {
	noun := "1 PDF"
	if count != 1 {
		noun = fmt.Sprintf("%d PDFs", count)
	}

	return fmt.Sprintf("Ready to redact %s.", noun)
}

func (t *RedactTool) ExecuteSingle(ctx context.Context, req models.JobRequest) (models.JobResultItem, *models.JobError) {
	parsed, parseErr := redactReqFields(req)
	if parseErr != nil {
		return pageOpFailureItem(firstInputPath(req.InputPaths), "", parseErr), parseErr
	}
	if parsed.Mode != "single" {
		jobErr := pageOpRequestError(engine.ErrorCodeRedactInvalidOptions, "mode must be single")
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
		jobErr = models.NewCanonicalJobError(engine.ErrorCodeRedactExecutionMissing, "redaction execution returned no result", nil)
	}

	return pageOpFailureItem(parsed.InputPath, pageOpPlannedOutputPath(plan), jobErr), jobErr
}

func (t *RedactTool) ExecuteBatch(ctx context.Context, req models.JobRequest, onProgress func(models.JobProgress)) ([]models.JobResultItem, *models.JobError) {
	parsed, parseErr := redactReqFields(req)
	if parseErr != nil {
		return nil, parseErr
	}
	if parsed.Mode != "batch" {
		return nil, pageOpRequestError(engine.ErrorCodeRedactInvalidOptions, "mode must be batch")
	}

	plan, planErr := t.Plan(ctx, req)
	if planErr != nil {
		return nil, planErr
	}

	return t.ExecutePlan(ctx, req, plan, onProgress)
}

// ExecutePlan redacts exactly the planned outputs, keeping plan order and
// partial success per item.
func (t *RedactTool) ExecutePlan(ctx context.Context, req models.JobRequest, plan models.PlanJobResponse, onProgress func(models.JobProgress)) ([]models.JobResultItem, *models.JobError) {
	parsed, parseErr := redactReqFields(req)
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

		outcome, redactErr := engine.RedactPDF(ctx, planned.InputPath, planned.OutputPath, parsed.Options)
		if redactErr != nil {
			jobErr := mapPageOpError(redactErr)
			item.Success = false
			item.Message = jobErr.Message
			item.Error = jobErr
			itemErrors[i] = jobErr
		} else {
			item.Success = true
			item.Message = redactSuccessMessage(outcome, planned.InputPath)
			item.Outputs = []string{planned.OutputPath}
			item.OutputCount = 1
			item.Details = redactDetails(outcome, planned.OutputPath)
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
		return completedPDFBatchItems(items, completed), models.NewCanonicalJobError(engine.ErrorCodeRedactFailed, "batch PDF redaction failed", map[string]any{"cause": runErr.Error()})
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
		return items, models.NewCanonicalJobError(engine.ErrorCodeRedactFailed, "one or more files failed in the PDF redaction batch", map[string]any{
			"fileErrors": fileErrors,
		})
	}

	return items, nil
}

type redactRequestFields struct {
	pageOpRequestFields
	Options engine.RedactOptions
}

func redactReqFields(req models.JobRequest) (redactRequestFields, *models.JobError) {
	base, parseErr := pageOpReqFields(req)
	if parseErr != nil {
		return redactRequestFields{}, parseErr
	}

	allowed := map[string]struct{}{
		"outputDir":                              {},
		redactOptionTerms:                        {},
		redactOptionUseRegex:                     {},
		redactOptionRegions:                      {},
		redactOptionPages:                        {},
		redactOptionStripHiddenLayers:            {},
		redactOptionRemoveUnsupportedImages:      {},
		redactOptionRemoveUnsupportedInlineImage: {},
	}
	unknown := make([]string, 0)
	for key := range req.Options {
		if _, ok := allowed[key]; !ok {
			unknown = append(unknown, key)
		}
	}
	if len(unknown) > 0 {
		sort.Strings(unknown)
		return redactRequestFields{}, pageOpRequestError(engine.ErrorCodeRedactInvalidOptions, fmt.Sprintf("unknown option(s): %s", strings.Join(unknown, ", ")))
	}

	options := engine.RedactOptions{}
	var optionErr *models.JobError
	if options.Terms, optionErr = redactStringOption(req.Options, redactOptionTerms); optionErr != nil {
		return redactRequestFields{}, optionErr
	}
	if options.Regions, optionErr = redactStringOption(req.Options, redactOptionRegions); optionErr != nil {
		return redactRequestFields{}, optionErr
	}
	if options.Pages, optionErr = redactStringOption(req.Options, redactOptionPages); optionErr != nil {
		return redactRequestFields{}, optionErr
	}
	if options.UseRegex, optionErr = redactBoolOption(req.Options, redactOptionUseRegex); optionErr != nil {
		return redactRequestFields{}, optionErr
	}
	if options.StripHiddenLayers, optionErr = redactBoolOption(req.Options, redactOptionStripHiddenLayers); optionErr != nil {
		return redactRequestFields{}, optionErr
	}
	if options.RemoveUnsupportedImages, optionErr = redactBoolOption(req.Options, redactOptionRemoveUnsupportedImages); optionErr != nil {
		return redactRequestFields{}, optionErr
	}
	if options.RemoveUnsupportedInlineImages, optionErr = redactBoolOption(req.Options, redactOptionRemoveUnsupportedInlineImage); optionErr != nil {
		return redactRequestFields{}, optionErr
	}

	if validationErr := engine.ValidateRedactOptions(options); validationErr != nil {
		return redactRequestFields{}, mapPageOpError(validationErr)
	}

	return redactRequestFields{
		pageOpRequestFields: base,
		Options:             options,
	}, nil
}

func redactStringOption(options map[string]any, key string) (string, *models.JobError) {
	if options == nil {
		return "", nil
	}
	raw, found := options[key]
	if !found || raw == nil {
		return "", nil
	}
	value, ok := raw.(string)
	if !ok {
		return "", pageOpRequestError(engine.ErrorCodeRedactInvalidOptions, fmt.Sprintf("options.%s must be a string", key))
	}
	return value, nil
}

func redactBoolOption(options map[string]any, key string) (bool, *models.JobError) {
	if options == nil {
		return false, nil
	}
	raw, found := options[key]
	if !found || raw == nil {
		return false, nil
	}
	value, ok := raw.(bool)
	if !ok {
		return false, pageOpRequestError(engine.ErrorCodeRedactInvalidOptions, fmt.Sprintf("options.%s must be true or false", key))
	}
	return value, nil
}

func redactEffectiveOptions(opts engine.RedactOptions) map[string]any {
	return map[string]any{
		redactOptionTerms:                        opts.Terms,
		redactOptionUseRegex:                     opts.UseRegex,
		redactOptionRegions:                      opts.Regions,
		redactOptionPages:                        opts.Pages,
		redactOptionStripHiddenLayers:            opts.StripHiddenLayers,
		redactOptionRemoveUnsupportedImages:      opts.RemoveUnsupportedImages,
		redactOptionRemoveUnsupportedInlineImage: opts.RemoveUnsupportedInlineImages,
	}
}

func redactSuccessMessage(outcome engine.RedactOutcome, inputPath string) string {
	return fmt.Sprintf(
		"Redacted %s: %d glyph(s) removed, %d text op(s) rewritten, %d path(s) neutralized, %d image(s) blanked/removed",
		filepath.Base(inputPath),
		outcome.Report.GlyphsRemoved,
		outcome.Report.TextOpsRewritten,
		outcome.Report.PathsNeutralized,
		outcome.Report.ImagesBlanked+outcome.Report.ImagesRemoved,
	)
}

func redactDetails(outcome engine.RedactOutcome, outputPath string) map[string]any {
	report := outcome.Report
	warnings := outcome.Warnings
	if warnings == nil {
		warnings = []string{}
	}
	issues := report.Verification.Issues
	if len(issues) > engine.RedactMaxVerificationIssues {
		issues = issues[:engine.RedactMaxVerificationIssues]
	}
	if issues == nil {
		issues = []string{}
	}
	return map[string]any{
		"outputPath":           outputPath,
		"pages":                report.Pages,
		"targets":              outcome.TargetCount,
		"matched":              outcome.Matched,
		"sizeBytes":            outcome.SizeBytes,
		"glyphsRemoved":        report.GlyphsRemoved,
		"textOpsRewritten":     report.TextOpsRewritten,
		"pathsNeutralized":     report.PathsNeutralized,
		"shadingsNeutralized":  report.ShadingsNeutralized,
		"inlineImagesRemoved":  report.InlineImagesRemoved,
		"imagesRemoved":        report.ImagesRemoved,
		"imagesBlanked":        report.ImagesBlanked,
		"imagesReencoded":      report.ImagesReencoded,
		"formsRedacted":        report.FormsRedacted,
		"hiddenLayersStripped": report.HiddenLayersStripped,
		"outlinesRemoved":      report.OutlinesRemoved,
		"removedInfoEntries":   report.RemovedInfoEntries,
		"removedXMP":           report.RemovedXMP,
		"removedAnnotations":   report.RemovedAnnotations,
		"removedAttachments":   report.RemovedAttachments,
		"removedJavaScript":    report.RemovedJavaScript,
		"removedFormFields":    report.RemovedFormFields,
		"removedThumbnails":    report.RemovedThumbnails,
		"structureTreeDropped": report.StructureTreeDropped,
		"prunedObjects":        report.PrunedObjects,
		"verified":             report.Verified,
		"secondaryTextCheck":   outcome.SecondaryTextCheck,
		"warnings":             warnings,
		"verification": map[string]any{
			"passed":               report.Verification.Passed,
			"textTargetsAbsent":    report.Verification.TextTargetsAbsent,
			"regionTargetsClear":   report.Verification.RegionTargetsClear,
			"sanitizationVerified": report.Verification.SanitizationVerified,
			"pagesPreserved":       report.Verification.PagesPreserved,
			"contentReadable":      report.Verification.ContentReadable,
			"unchangedPages":       report.Verification.UnchangedPages,
			"issues":               issues,
		},
	}
}
