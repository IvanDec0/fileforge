package files

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"filippo.io/age"

	"fileforge-desktop/internal/models"
	"fileforge-desktop/internal/outputplan"
)

const (
	// ToolIDFilesDecrypt decrypts age files.
	ToolIDFilesDecrypt = "tool.files.decrypt"

	decryptOptionMode         = "mode"
	decryptOptionPassword     = "password"
	decryptOptionIdentityPath = "identityPath"

	decryptModePassphrase = "passphrase"
	decryptModeIdentity   = "identity"

	ErrorCodeDecryptInputRequired    = "FILES_DECRYPT_INPUT_REQUIRED"
	ErrorCodeDecryptInputNotFound    = "FILES_DECRYPT_INPUT_NOT_FOUND"
	ErrorCodeDecryptInputInvalid     = "FILES_DECRYPT_INPUT_INVALID"
	ErrorCodeDecryptModeInvalid      = "FILES_DECRYPT_MODE_INVALID"
	ErrorCodeDecryptOptionInvalid    = "FILES_DECRYPT_OPTION_INVALID"
	ErrorCodeDecryptOutputDirInvalid = "FILES_DECRYPT_OUTPUT_DIR_INVALID"
	ErrorCodeDecryptOutputExists     = "FILES_DECRYPT_OUTPUT_EXISTS"
	ErrorCodeDecryptPasswordRequired = "FILES_DECRYPT_PASSWORD_REQUIRED"
	ErrorCodeDecryptIdentityRequired = "FILES_DECRYPT_IDENTITY_REQUIRED"
	ErrorCodeDecryptIdentityNotFound = "FILES_DECRYPT_IDENTITY_NOT_FOUND"
	ErrorCodeDecryptIdentityInvalid  = "FILES_DECRYPT_IDENTITY_INVALID"
	ErrorCodeDecryptWrongPassword    = "FILES_DECRYPT_WRONG_PASSWORD"
	ErrorCodeDecryptWrongIdentity    = "FILES_DECRYPT_WRONG_IDENTITY"
	ErrorCodeDecryptTampered         = "FILES_DECRYPT_TAMPERED"
	ErrorCodeDecryptExecution        = "FILES_DECRYPT_EXECUTION"
	ErrorCodeDecryptVerifyFailed     = "FILES_DECRYPT_VERIFY_FAILED"
	ErrorCodeDecryptCancelled        = "FILES_DECRYPT_CANCELLED"
)

// DecryptTool decrypts age files with a passphrase or an identity file path.
// Passwords and identity file contents are read from the request only and
// never enter the plan's effective options, results, errors, events or history.
type DecryptTool struct{}

func NewDecryptTool() *DecryptTool {
	return &DecryptTool{}
}

func (t *DecryptTool) ID() string {
	return ToolIDFilesDecrypt
}

func (t *DecryptTool) Capability() string {
	return ToolIDFilesDecrypt
}

func (t *DecryptTool) Manifest() models.ToolManifest {
	return models.ToolManifest{
		ToolID:           t.ID(),
		Name:             "Decrypt File",
		Description:      "Decrypt age files with a passphrase or a local age identity file (AGE-SECRET-KEY-...)",
		Domain:           "files",
		Capability:       t.Capability(),
		Version:          "1.0",
		SupportsSingle:   true,
		SupportsBatch:    true,
		InputExtensions:  []string{ageFileExtension},
		OutputExtensions: []string{"*"},
		RuntimeDeps:      []string{},
		Tags:             []string{"decrypt", "age", "files", "privacy", "passphrase", "identity"},
		ResourceClass:    "io",
	}
}

func (t *DecryptTool) RuntimeState(_ context.Context) models.ToolRuntimeState {
	return models.ToolRuntimeState{Status: "enabled", Healthy: true}
}

func (t *DecryptTool) Validate(ctx context.Context, req models.JobRequest) *models.JobError {
	_, planErr := t.Plan(ctx, req)
	return planErr
}

type decryptRequest struct {
	inputPaths   []string
	outputDir    string
	mode         string
	password     string
	identityPath string
}

func parseDecryptRequest(req models.JobRequest) (decryptRequest, *models.JobError) {
	if modeErr := cryptoInputMode(req, ErrorCodeDecryptOptionInvalid); modeErr != nil {
		return decryptRequest{}, modeErr
	}
	if len(req.InputPaths) == 0 {
		return decryptRequest{}, models.NewCanonicalJobError(ErrorCodeDecryptInputRequired, "Choose at least one .age file to decrypt.", nil)
	}
	if req.Mode == "single" && len(req.InputPaths) != 1 {
		return decryptRequest{}, models.NewCanonicalJobError(ErrorCodeDecryptInputRequired, "single mode requires exactly one file", nil)
	}

	inputPaths := make([]string, 0, len(req.InputPaths))
	for _, rawPath := range req.InputPaths {
		trimmed := strings.TrimSpace(rawPath)
		if trimmed == "" {
			return decryptRequest{}, models.NewCanonicalJobError(ErrorCodeDecryptInputRequired, "inputPaths contains an empty entry", nil)
		}
		inputPaths = append(inputPaths, trimmed)
	}

	outputDir := strings.TrimSpace(req.OutputDir)
	if outputDir == "" {
		outputDir = optionString(req.Options, "outputDir")
	}
	if outputDir != "" {
		outputDir = filepath.Clean(outputDir)
	}

	mode := strings.ToLower(strings.TrimSpace(optionString(req.Options, decryptOptionMode)))
	if mode == "" {
		mode = decryptModePassphrase
	}
	if mode != decryptModePassphrase && mode != decryptModeIdentity {
		return decryptRequest{}, models.NewCanonicalJobError(
			ErrorCodeDecryptModeInvalid,
			"options.mode must be passphrase or identity",
			map[string]any{"mode": mode},
		)
	}

	password, passwordPresent, passwordErr := cryptoStringOption(req.Options, decryptOptionPassword, ErrorCodeDecryptOptionInvalid)
	if passwordErr != nil {
		return decryptRequest{}, passwordErr
	}
	identityRaw, identityPresent, identityErr := cryptoStringOption(req.Options, decryptOptionIdentityPath, ErrorCodeDecryptOptionInvalid)
	if identityErr != nil {
		return decryptRequest{}, identityErr
	}
	identityPath := strings.TrimSpace(identityRaw)

	switch mode {
	case decryptModePassphrase:
		if !passwordPresent || len(password) == 0 {
			return decryptRequest{}, models.NewCanonicalJobError(ErrorCodeDecryptPasswordRequired, "options.password is required for passphrase mode", nil)
		}
		if identityPresent && identityPath != "" {
			return decryptRequest{}, models.NewCanonicalJobError(ErrorCodeDecryptOptionInvalid, "options.identityPath is only supported in identity mode", nil)
		}
	case decryptModeIdentity:
		if !identityPresent || identityPath == "" {
			return decryptRequest{}, models.NewCanonicalJobError(ErrorCodeDecryptIdentityRequired, "options.identityPath is required for identity mode", nil)
		}
		if strings.Contains(identityPath, "AGE-SECRET-KEY-") {
			return decryptRequest{}, models.NewCanonicalJobError(ErrorCodeDecryptOptionInvalid, "options.identityPath must be the path to an identity file, not a secret key", nil)
		}
		if passwordPresent && password != "" {
			return decryptRequest{}, models.NewCanonicalJobError(ErrorCodeDecryptOptionInvalid, "options.password is only supported in passphrase mode", nil)
		}
	}

	return decryptRequest{
		inputPaths:   inputPaths,
		outputDir:    outputDir,
		mode:         mode,
		password:     password,
		identityPath: identityPath,
	}, nil
}

func decryptOutputDirFor(req decryptRequest, inputPath string) string {
	if req.outputDir != "" {
		return req.outputDir
	}

	return filepath.Dir(inputPath)
}

func (t *DecryptTool) Plan(_ context.Context, req models.JobRequest) (models.PlanJobResponse, *models.JobError) {
	plan := models.PlanJobResponse{Outputs: []models.PlannedOutput{}}
	parsed, parseErr := parseDecryptRequest(req)
	if parseErr != nil {
		return decryptPlanFailure(plan, nil, parseErr)
	}
	effective := map[string]any{decryptOptionMode: parsed.mode}

	if parsed.outputDir != "" {
		if dirErr := validateCryptoOutputDir(parsed.outputDir); dirErr != nil {
			return decryptPlanFailure(plan, effective, models.NewCanonicalJobError(
				ErrorCodeDecryptOutputDirInvalid,
				fmt.Sprintf("%s is not a usable output folder", filepath.Base(parsed.outputDir)),
				map[string]any{"outputDir": parsed.outputDir},
			))
		}
	}

	for _, inputPath := range parsed.inputPaths {
		info, statErr := os.Stat(inputPath)
		if statErr != nil {
			code := ErrorCodeDecryptInputInvalid
			message := fmt.Sprintf("%s cannot be accessed", filepath.Base(inputPath))
			if errors.Is(statErr, os.ErrNotExist) {
				code = ErrorCodeDecryptInputNotFound
				message = fmt.Sprintf("%s was not found", filepath.Base(inputPath))
			}
			return decryptPlanFailure(plan, effective, models.NewCanonicalJobError(code, message, map[string]any{"inputPath": inputPath}))
		}
		if info.IsDir() || !info.Mode().IsRegular() {
			return decryptPlanFailure(plan, effective, models.NewCanonicalJobError(
				ErrorCodeDecryptInputInvalid,
				fmt.Sprintf("%s is not a regular file", filepath.Base(inputPath)),
				map[string]any{"inputPath": inputPath},
			))
		}
		if headerErr := ageInputHeaderValid(inputPath); headerErr != nil {
			return decryptPlanFailure(plan, effective, models.NewCanonicalJobError(
				ErrorCodeDecryptInputInvalid,
				fmt.Sprintf("%s is not a valid age encrypted file", filepath.Base(inputPath)),
				map[string]any{"inputPath": inputPath},
			))
		}
	}

	used := make(map[string]struct{}, len(parsed.inputPaths))
	for _, inputPath := range parsed.inputPaths {
		outputplan.MarkUsed(used, inputPath)
	}

	outputs := make([]models.PlannedOutput, 0, len(parsed.inputPaths))
	warnings := make([]string, 0)
	for _, inputPath := range parsed.inputPaths {
		planned := agePlannedDecryptOutput(inputPath, decryptOutputDirFor(parsed, inputPath), used)
		outputs = append(outputs, planned)
		warnings = append(warnings, planned.Warnings...)
	}
	warnings = append(warnings, "Decryption needs the matching passphrase or age identity file; without it the data cannot be recovered.")

	plan.Success = true
	plan.Message = decryptPlanMessage(len(outputs))
	plan.Outputs = outputs
	plan.Warnings = warnings
	plan.EffectiveOptions = effective

	return plan, nil
}

func decryptPlanMessage(count int) string {
	if count == 1 {
		return "Ready to decrypt 1 file."
	}

	return fmt.Sprintf("Ready to decrypt %d files.", count)
}

func decryptPlanFailure(plan models.PlanJobResponse, effective map[string]any, jobErr *models.JobError) (models.PlanJobResponse, *models.JobError) {
	plan.Success = false
	plan.Message = jobErr.Message
	plan.Error = jobErr
	if effective != nil {
		plan.EffectiveOptions = effective
	}

	return plan, jobErr
}

func (t *DecryptTool) ExecutePlan(ctx context.Context, req models.JobRequest, plan models.PlanJobResponse, onProgress func(models.JobProgress)) ([]models.JobResultItem, *models.JobError) {
	parsed, parseErr := parseDecryptRequest(req)
	if parseErr != nil {
		return nil, parseErr
	}
	identities, identityErr := loadDecryptIdentities(parsed.mode, parsed.password, parsed.identityPath)
	if identityErr != nil {
		items := make([]models.JobResultItem, 0, len(plan.Outputs))
		for _, planned := range plan.Outputs {
			items = append(items, decryptFailureItem(planned.InputPath, planned.OutputPath, parsed.mode, identityErr))
		}
		return items, identityErr
	}

	items := make([]models.JobResultItem, 0, len(plan.Outputs))
	total := len(plan.Outputs)
	for index, planned := range plan.Outputs {
		if ctx != nil && ctx.Err() != nil {
			return items, models.NewCanonicalJobError(ErrorCodeDecryptCancelled, ctx.Err().Error(), nil)
		}
		item := executeDecryptItem(ctx, planned, parsed, identities)
		items = append(items, item)
		if ctx != nil && ctx.Err() != nil {
			return items, models.NewCanonicalJobError(ErrorCodeDecryptCancelled, ctx.Err().Error(), nil)
		}
		if onProgress != nil {
			onProgress(models.JobProgress{
				Current: index + 1,
				Total:   total,
				Stage:   "decrypting",
				Message: fmt.Sprintf("Decrypting %s", filepath.Base(planned.InputPath)),
			})
		}
	}

	if first := firstDecryptItemError(items); first != nil {
		return items, first
	}

	return items, nil
}

func decryptFailureItem(inputPath, outputPath, mode string, jobErr *models.JobError) models.JobResultItem {
	item := models.JobResultItem{
		InputPath:  inputPath,
		OutputPath: outputPath,
		Success:    false,
		Message:    jobErr.Message,
		Error:      jobErr,
	}
	if mode != "" {
		item.Details = map[string]any{"mode": mode}
	}

	return item
}

func decryptOpenError(mode string, inputPath string, err error) *models.JobError {
	details := map[string]any{"inputPath": inputPath}
	var noMatch *age.NoIdentityMatchError
	if errors.As(err, &noMatch) {
		if mode == decryptModePassphrase {
			return models.NewCanonicalJobError(ErrorCodeDecryptWrongPassword, "the passphrase does not match this file", details)
		}
		return models.NewCanonicalJobError(ErrorCodeDecryptWrongIdentity, "the identity file does not match this file", details)
	}
	if strings.Contains(err.Error(), "failed to read header") {
		details["reason"] = err.Error()
		return models.NewCanonicalJobError(ErrorCodeDecryptInputInvalid, "the file is not a valid age encrypted file", details)
	}
	details["reason"] = err.Error()

	return models.NewCanonicalJobError(ErrorCodeDecryptTampered, "the encrypted file could not be authenticated; it may be corrupt or modified", details)
}

func executeDecryptItem(ctx context.Context, planned models.PlannedOutput, parsed decryptRequest, identities decryptIdentitySet) models.JobResultItem {
	fail := func(jobErr *models.JobError) models.JobResultItem {
		return decryptFailureItem(planned.InputPath, planned.OutputPath, parsed.mode, jobErr)
	}

	if planned.OutputPath == "" {
		return fail(models.NewCanonicalJobError(ErrorCodeDecryptExecution, "the plan has no output path; plan the job again", map[string]any{"inputPath": planned.InputPath}))
	}
	if filepath.Clean(planned.OutputPath) == filepath.Clean(planned.InputPath) {
		return fail(models.NewCanonicalJobError(ErrorCodeDecryptExecution, "the output path would overwrite the input file", map[string]any{"inputPath": planned.InputPath, "outputPath": planned.OutputPath}))
	}

	source, openErr := os.Open(planned.InputPath)
	if openErr != nil {
		if errors.Is(openErr, os.ErrNotExist) {
			return fail(models.NewCanonicalJobError(ErrorCodeDecryptInputNotFound, fmt.Sprintf("%s was not found", filepath.Base(planned.InputPath)), map[string]any{"inputPath": planned.InputPath}))
		}
		return fail(models.NewCanonicalJobError(ErrorCodeDecryptExecution, fmt.Sprintf("%s could not be opened", filepath.Base(planned.InputPath)), map[string]any{"inputPath": planned.InputPath, "reason": openErr.Error()}))
	}
	defer source.Close()
	inputInfo, statErr := source.Stat()
	if statErr != nil || !inputInfo.Mode().IsRegular() {
		return fail(models.NewCanonicalJobError(ErrorCodeDecryptInputInvalid, fmt.Sprintf("%s is not a regular file", filepath.Base(planned.InputPath)), map[string]any{"inputPath": planned.InputPath}))
	}

	reader, decryptErr := age.Decrypt(source, identities.identities...)
	if decryptErr != nil {
		return fail(decryptOpenError(parsed.mode, planned.InputPath, decryptErr))
	}

	targetDir := filepath.Dir(planned.OutputPath)
	staged, createErr := os.CreateTemp(targetDir, cryptoTempPattern)
	if createErr != nil {
		return fail(models.NewCanonicalJobError(ErrorCodeDecryptOutputDirInvalid, fmt.Sprintf("%s is not a writable output folder", filepath.Base(targetDir)), map[string]any{"outputDir": targetDir, "reason": createErr.Error()}))
	}
	stagedPath := staged.Name()
	stagedPublished := false
	stagedClosed := false
	cleanupStaged := func() {
		if !stagedClosed {
			_ = staged.Close()
			stagedClosed = true
		}
		if !stagedPublished {
			_ = os.Remove(stagedPath)
		}
	}
	defer func() {
		if !stagedPublished {
			cleanupStaged()
		}
	}()

	buf := make([]byte, cryptoCopyWeight)
	plainBytes, copyErr := copyWithContext(ctx, staged, reader, buf)
	if copyErr != nil {
		if ctx != nil && ctx.Err() != nil {
			return fail(models.NewCanonicalJobError(ErrorCodeDecryptCancelled, ctx.Err().Error(), map[string]any{"inputPath": planned.InputPath, "bytesWritten": plainBytes}))
		}
		details := map[string]any{"inputPath": planned.InputPath, "reason": copyErr.Error()}
		return fail(models.NewCanonicalJobError(ErrorCodeDecryptTampered, "the encrypted file failed authentication; it may be corrupt or modified", details))
	}
	if syncErr := staged.Sync(); syncErr != nil {
		return fail(models.NewCanonicalJobError(ErrorCodeDecryptExecution, fmt.Sprintf("%s could not be written", filepath.Base(planned.OutputPath)), map[string]any{"outputPath": planned.OutputPath, "reason": syncErr.Error()}))
	}
	if chmodErr := staged.Chmod(stageFilePermissions(inputInfo)); chmodErr != nil {
		return fail(models.NewCanonicalJobError(ErrorCodeDecryptExecution, fmt.Sprintf("%s could not be written", filepath.Base(planned.OutputPath)), map[string]any{"outputPath": planned.OutputPath, "reason": chmodErr.Error()}))
	}
	if closeErr := staged.Close(); closeErr != nil {
		stagedClosed = true
		return fail(models.NewCanonicalJobError(ErrorCodeDecryptExecution, fmt.Sprintf("%s could not be written", filepath.Base(planned.OutputPath)), map[string]any{"outputPath": planned.OutputPath, "reason": closeErr.Error()}))
	}
	stagedClosed = true

	if publishErr := publishStagedFile(stagedPath, planned.OutputPath); publishErr != nil {
		if errors.Is(publishErr, os.ErrExist) {
			return fail(models.NewCanonicalJobError(ErrorCodeDecryptOutputExists, fmt.Sprintf("%s already exists; nothing was overwritten", filepath.Base(planned.OutputPath)), map[string]any{"outputPath": planned.OutputPath}))
		}
		return fail(models.NewCanonicalJobError(ErrorCodeDecryptExecution, fmt.Sprintf("%s could not be published", filepath.Base(planned.OutputPath)), map[string]any{"outputPath": planned.OutputPath, "reason": publishErr.Error()}))
	}
	stagedPublished = true

	outputInfo, outputStatErr := os.Stat(planned.OutputPath)
	if outputStatErr != nil || outputInfo.Size() != plainBytes {
		_ = os.Remove(planned.OutputPath)
		return fail(models.NewCanonicalJobError(ErrorCodeDecryptVerifyFailed, fmt.Sprintf("%s could not be verified after decryption", filepath.Base(planned.OutputPath)), map[string]any{"outputPath": planned.OutputPath}))
	}

	return models.JobResultItem{
		InputPath:   planned.InputPath,
		OutputPath:  planned.OutputPath,
		Outputs:     []string{planned.OutputPath},
		OutputCount: 1,
		Success:     true,
		Message:     fmt.Sprintf("Decrypted to %s", filepath.Base(planned.OutputPath)),
		Details: map[string]any{
			"mode":       parsed.mode,
			"inputSize":  inputInfo.Size(),
			"sizeBytes":  plainBytes,
			"outputSize": outputInfo.Size(),
			"verified":   true,
		},
	}
}

func firstDecryptItemError(items []models.JobResultItem) *models.JobError {
	for _, item := range items {
		if !item.Success && item.Error != nil {
			return item.Error
		}
	}

	return nil
}
