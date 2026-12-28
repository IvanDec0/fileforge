package pdf

import (
	"context"
	"encoding/json"
	"fmt"
	"math"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"fileforge-desktop/internal/models"
	"fileforge-desktop/internal/outputplan"
	"fileforge-desktop/internal/pdf/engine"
	"fileforge-desktop/internal/utils"
)

const (
	// ToolIDPDFSign signs PDFs with a local PKCS#12 or PEM certificate.
	ToolIDPDFSign = "tool.pdf.sign"

	signOutputSuffix = "_signed"

	signOptionCertificatePath = "certificatePath"
	signOptionPrivateKeyPath  = "privateKeyPath"
	signOptionPassword        = "password"
	signOptionReason          = "reason"
	signOptionLocation        = "location"
	signOptionName            = "name"
	signOptionContactInfo     = "contactInfo"
	signOptionVisible         = "visible"
	signOptionPage            = "page"
	signOptionX               = "x"
	signOptionY               = "y"
	signOptionWidth           = "width"
	signOptionHeight          = "height"
	signOptionFontSize        = "fontSize"
)

// SignTool signs PDF copies with PAdES B-B detached CMS signatures. The
// password is read from the request only: it never enters the plan's effective
// options, a result item, an error, the history or the audit log. The signed
// bytes are verified with pdfsign.Verify before publishing.
type SignTool struct{}

func NewSignTool() *SignTool {
	return &SignTool{}
}

func (t *SignTool) ID() string {
	return ToolIDPDFSign
}

func (t *SignTool) Capability() string {
	return ToolIDPDFSign
}

func (t *SignTool) Manifest() models.ToolManifest {
	return models.ToolManifest{
		ToolID:           t.ID(),
		Name:             "PDF Sign",
		Description:      "Sign PDFs with a local PKCS#12 or PEM certificate, invisible or with a visible signature box",
		Domain:           "pdf",
		Capability:       t.Capability(),
		Version:          "1.0",
		SupportsSingle:   true,
		SupportsBatch:    true,
		InputExtensions:  []string{"pdf"},
		OutputExtensions: []string{"pdf"},
		RuntimeDeps:      []string{},
		Tags:             []string{"pdf", "sign", "signature", "pades", "certificate", "pkcs12"},
		ResourceClass:    "cpu",
	}
}

func (t *SignTool) RuntimeState(_ context.Context) models.ToolRuntimeState {
	return models.ToolRuntimeState{Status: "enabled", Healthy: true}
}

func (t *SignTool) Validate(ctx context.Context, req models.JobRequest) *models.JobError {
	_, planErr := t.Plan(ctx, req)
	return planErr
}

// Plan resolves one collision-safe <stem>_signed.pdf destination per input and
// validates the options without reading the certificate, key or password. The
// effective options never include the password.
func (t *SignTool) Plan(_ context.Context, req models.JobRequest) (models.PlanJobResponse, *models.JobError) {
	plan := models.PlanJobResponse{Outputs: []models.PlannedOutput{}}

	parsed, parseErr := signReqFields(req)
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

		planned := planPageOpFileOutput(inputPath, filepath.Clean(targetDir), signOutputSuffix, used)
		outputs = append(outputs, planned)
		warnings = append(warnings, planned.Warnings...)
	}
	warnings = append(warnings, "PAdES B-B signatures carry no trusted timestamp or revocation check; FileForge verifies the signed bytes but does not prove trust in the certificate chain.")

	plan.Success = true
	plan.Message = signPlanMessage(len(outputs))
	plan.Outputs = outputs
	plan.Warnings = warnings
	plan.EffectiveOptions = signEffectiveOptions(parsed.Options)

	return plan, nil
}

func (t *SignTool) ExecuteSingle(ctx context.Context, req models.JobRequest) (models.JobResultItem, *models.JobError) {
	parsed, parseErr := signReqFields(req)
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
		jobErr = models.NewCanonicalJobError(engine.ErrorCodeSignMissingResult, "sign execution returned no result", nil)
	}

	return pageOpFailureItem(parsed.InputPath, pageOpPlannedOutputPath(plan), jobErr), jobErr
}

func (t *SignTool) ExecuteBatch(ctx context.Context, req models.JobRequest, onProgress func(models.JobProgress)) ([]models.JobResultItem, *models.JobError) {
	parsed, parseErr := signReqFields(req)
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

// ExecutePlan signs exactly the planned outputs. Each item loads the
// certificate material and verifies its output before publishing; details
// never carry a password.
func (t *SignTool) ExecutePlan(ctx context.Context, req models.JobRequest, plan models.PlanJobResponse, onProgress func(models.JobProgress)) ([]models.JobResultItem, *models.JobError) {
	parsed, parseErr := signReqFields(req)
	if parseErr != nil {
		return nil, parseErr
	}
	options := parsed.Options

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

		outcome, signErr := engine.SignPDF(ctx, planned.InputPath, planned.OutputPath, options)
		if signErr != nil {
			jobErr := mapPageOpError(signErr)
			item.Success = false
			item.Message = jobErr.Message
			item.Error = jobErr
			itemErrors[i] = jobErr
		} else {
			item.Success = true
			item.Message = "PDF signed"
			item.Outputs = []string{planned.OutputPath}
			item.OutputCount = 1
			item.Details = signDetails(outcome, planned.OutputPath)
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
		return completedPDFBatchItems(items, completed), models.NewCanonicalJobError(engine.ErrorCodeSignFailed, "batch signing failed", map[string]any{"cause": runErr.Error()})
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
		return items, models.NewCanonicalJobError(engine.ErrorCodeSignFailed, "one or more files failed in the signing batch", map[string]any{
			"fileErrors": fileErrors,
		})
	}

	return items, nil
}

type signRequestFields struct {
	pageOpRequestFields
	Options engine.SignOptions
}

func signReqFields(req models.JobRequest) (signRequestFields, *models.JobError) {
	base, parseErr := pageOpReqFields(req)
	if parseErr != nil {
		return signRequestFields{}, parseErr
	}

	allowed := map[string]struct{}{
		"outputDir":               {},
		signOptionCertificatePath: {},
		signOptionPrivateKeyPath:  {},
		signOptionPassword:        {},
		signOptionReason:          {},
		signOptionLocation:        {},
		signOptionName:            {},
		signOptionContactInfo:     {},
		signOptionVisible:         {},
		signOptionPage:            {},
		signOptionX:               {},
		signOptionY:               {},
		signOptionWidth:           {},
		signOptionHeight:          {},
		signOptionFontSize:        {},
	}
	unknown := make([]string, 0)
	for key := range req.Options {
		if _, ok := allowed[key]; !ok {
			unknown = append(unknown, key)
		}
	}
	if len(unknown) > 0 {
		sort.Strings(unknown)
		return signRequestFields{}, pageOpRequestError(engine.ErrorCodeSignInvalidOptions, fmt.Sprintf("unknown option(s): %s", strings.Join(unknown, ", ")))
	}

	opts := engine.SignOptions{
		Page:   engine.SignDefaultPage,
		X:      engine.SignDefaultX,
		Y:      engine.SignDefaultY,
		Width:  engine.SignDefaultWidth,
		Height: engine.SignDefaultHeight,
	}
	var err *models.JobError
	if opts.CertificatePath, err = signPathOption(req.Options, signOptionCertificatePath); err != nil {
		return signRequestFields{}, err
	}
	if opts.PrivateKeyPath, err = signPathOption(req.Options, signOptionPrivateKeyPath); err != nil {
		return signRequestFields{}, err
	}
	if opts.Password, err = signPassword(req.Options); err != nil {
		return signRequestFields{}, err
	}
	if opts.Reason, err = signTextOption(req.Options, signOptionReason); err != nil {
		return signRequestFields{}, err
	}
	if opts.Location, err = signTextOption(req.Options, signOptionLocation); err != nil {
		return signRequestFields{}, err
	}
	if opts.Name, err = signTextOption(req.Options, signOptionName); err != nil {
		return signRequestFields{}, err
	}
	if opts.ContactInfo, err = signTextOption(req.Options, signOptionContactInfo); err != nil {
		return signRequestFields{}, err
	}
	if opts.Visible, err = signBoolOption(req.Options, signOptionVisible); err != nil {
		return signRequestFields{}, err
	}

	page, pageSet, pageErr := pageOpIntOption(req.Options, signOptionPage)
	if pageErr != nil {
		return signRequestFields{}, pageOpRequestError(engine.ErrorCodeSignInvalidOptions, pageErr.Message)
	}
	if pageSet {
		opts.Page = page
	}
	if opts.X, err = signFloatOption(req.Options, signOptionX, opts.X); err != nil {
		return signRequestFields{}, err
	}
	if opts.Y, err = signFloatOption(req.Options, signOptionY, opts.Y); err != nil {
		return signRequestFields{}, err
	}
	if opts.Width, err = signFloatOption(req.Options, signOptionWidth, opts.Width); err != nil {
		return signRequestFields{}, err
	}
	if opts.Height, err = signFloatOption(req.Options, signOptionHeight, opts.Height); err != nil {
		return signRequestFields{}, err
	}
	if opts.FontSize, err = signFloatOption(req.Options, signOptionFontSize, 0); err != nil {
		return signRequestFields{}, err
	}

	if optionErr := engine.ValidateSignOptions(opts); optionErr != nil {
		return signRequestFields{}, mapPageOpError(optionErr)
	}

	return signRequestFields{
		pageOpRequestFields: base,
		Options:             opts,
	}, nil
}

func signPathOption(options map[string]any, key string) (string, *models.JobError) {
	if options == nil {
		return "", nil
	}
	raw, found := options[key]
	if !found || raw == nil {
		return "", nil
	}
	value, ok := raw.(string)
	if !ok {
		return "", pageOpRequestError(engine.ErrorCodeSignInvalidOptions, fmt.Sprintf("options.%s must be a string", key))
	}

	return strings.TrimSpace(value), nil
}

func signTextOption(options map[string]any, key string) (string, *models.JobError) {
	if options == nil {
		return "", nil
	}
	raw, found := options[key]
	if !found || raw == nil {
		return "", nil
	}
	value, ok := raw.(string)
	if !ok {
		return "", pageOpRequestError(engine.ErrorCodeSignInvalidOptions, fmt.Sprintf("options.%s must be a string", key))
	}

	return strings.TrimSpace(value), nil
}

func signPassword(options map[string]any) (string, *models.JobError) {
	if options == nil {
		return "", nil
	}
	raw, found := options[signOptionPassword]
	if !found || raw == nil {
		return "", nil
	}
	value, ok := raw.(string)
	if !ok {
		return "", pageOpRequestError(engine.ErrorCodeSignInvalidOptions, "options.password must be a string")
	}

	return value, nil
}

func signBoolOption(options map[string]any, key string) (bool, *models.JobError) {
	if options == nil {
		return false, nil
	}
	raw, found := options[key]
	if !found || raw == nil {
		return false, nil
	}
	value, ok := raw.(bool)
	if !ok {
		return false, pageOpRequestError(engine.ErrorCodeSignInvalidOptions, fmt.Sprintf("options.%s must be a boolean", key))
	}

	return value, nil
}

func signFloatOption(options map[string]any, key string, fallback float64) (float64, *models.JobError) {
	if options == nil {
		return fallback, nil
	}
	raw, found := options[key]
	if !found || raw == nil {
		return fallback, nil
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
			return 0, pageOpRequestError(engine.ErrorCodeSignInvalidOptions, fmt.Sprintf("options.%s must be a number", key))
		}
		value = parsed
	default:
		return 0, pageOpRequestError(engine.ErrorCodeSignInvalidOptions, fmt.Sprintf("options.%s must be a number", key))
	}
	if math.IsNaN(value) || math.IsInf(value, 0) || math.Abs(value) > pageOpOptionIntegerLimit {
		return 0, pageOpRequestError(engine.ErrorCodeSignInvalidOptions, fmt.Sprintf("options.%s must be a finite number", key))
	}

	return value, nil
}

// signEffectiveOptions is the plan echo shown to the UI and MCP. It is built
// from a fixed allowlist so the password can never be added by accident.
func signEffectiveOptions(opts engine.SignOptions) map[string]any {
	effective := map[string]any{
		signOptionCertificatePath: opts.CertificatePath,
		signOptionPrivateKeyPath:  opts.PrivateKeyPath,
		signOptionReason:          opts.Reason,
		signOptionLocation:        opts.Location,
		signOptionName:            opts.Name,
		signOptionContactInfo:     opts.ContactInfo,
		signOptionVisible:         opts.Visible,
		signOptionPage:            opts.Page,
		signOptionX:               opts.X,
		signOptionY:               opts.Y,
		signOptionWidth:           opts.Width,
		signOptionHeight:          opts.Height,
	}
	if opts.FontSize > 0 {
		effective[signOptionFontSize] = opts.FontSize
	}

	return effective
}

func signDetails(outcome engine.SignOutcome, outputPath string) map[string]any {
	details := map[string]any{
		"fieldName":       outcome.FieldName,
		"signerSubject":   outcome.SignerSubject,
		"signerIssuer":    outcome.SignerIssuer,
		"serialNumber":    outcome.SerialNumber,
		"signingTime":     outcome.SigningTime.UTC().Format(time.RFC3339),
		"digestAlgorithm": outcome.DigestAlgorithm,
		"page":            outcome.Page,
		"visible":         outcome.Visible,
		"outputPath":      outputPath,
		"verified":        outcome.Verified,
		"verification": map[string]any{
			"signatureValid":        outcome.SignatureValid,
			"digestValid":           outcome.DigestValid,
			"signedAttributesValid": outcome.SignedAttributesValid,
			"chainTrusted":          outcome.ChainTrusted,
			"coversWholeDocument":   outcome.CoversWholeDocument,
			"warningCount":          outcome.WarningCount,
		},
	}
	if outcome.CertificateCount > 0 {
		details["certificateCount"] = outcome.CertificateCount
	}
	if outcome.SizeBytes > 0 {
		details["sizeBytes"] = outcome.SizeBytes
	}

	return details
}

func signPlanMessage(count int) string {
	noun := "1 PDF"
	if count != 1 {
		noun = fmt.Sprintf("%d PDFs", count)
	}

	return fmt.Sprintf("Ready to sign %s.", noun)
}
