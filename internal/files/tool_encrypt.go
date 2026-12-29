package files

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"

	"filippo.io/age"

	"fileforge-desktop/internal/models"
	"fileforge-desktop/internal/outputplan"
)

const (
	// ToolIDFilesEncrypt encrypts files with age.
	ToolIDFilesEncrypt = "tool.files.encrypt"

	encryptOptionMode      = "mode"
	encryptOptionPassword  = "password"
	encryptOptionRecipient = "recipient"

	encryptModePassphrase = "passphrase"
	encryptModeRecipient  = "recipient"

	ErrorCodeEncryptInputRequired     = "FILES_ENCRYPT_INPUT_REQUIRED"
	ErrorCodeEncryptInputNotFound     = "FILES_ENCRYPT_INPUT_NOT_FOUND"
	ErrorCodeEncryptInputInvalid      = "FILES_ENCRYPT_INPUT_INVALID"
	ErrorCodeEncryptModeInvalid       = "FILES_ENCRYPT_MODE_INVALID"
	ErrorCodeEncryptOptionInvalid     = "FILES_ENCRYPT_OPTION_INVALID"
	ErrorCodeEncryptOutputDirInvalid  = "FILES_ENCRYPT_OUTPUT_DIR_INVALID"
	ErrorCodeEncryptOutputExists      = "FILES_ENCRYPT_OUTPUT_EXISTS"
	ErrorCodeEncryptPasswordRequired  = "FILES_ENCRYPT_PASSWORD_REQUIRED"
	ErrorCodeEncryptRecipientRequired = "FILES_ENCRYPT_RECIPIENT_REQUIRED"
	ErrorCodeEncryptRecipientInvalid  = "FILES_ENCRYPT_RECIPIENT_INVALID"
	ErrorCodeEncryptExecution         = "FILES_ENCRYPT_EXECUTION"
	ErrorCodeEncryptVerifyFailed      = "FILES_ENCRYPT_VERIFY_FAILED"
	ErrorCodeEncryptCancelled         = "FILES_ENCRYPT_CANCELLED"
)

// EncryptTool encrypts files with age to a collision-safe <stem>.age output.
// Passwords are read from the request only and never enter the plan's
// effective options, results, errors, events, history or presets.
type EncryptTool struct{}

func NewEncryptTool() *EncryptTool {
	return &EncryptTool{}
}

func (t *EncryptTool) ID() string {
	return ToolIDFilesEncrypt
}

func (t *EncryptTool) Capability() string {
	return ToolIDFilesEncrypt
}

func (t *EncryptTool) Manifest() models.ToolManifest {
	return models.ToolManifest{
		ToolID:           t.ID(),
		Name:             "Encrypt File",
		Description:      "Encrypt files with age using a passphrase or an X25519 public key (age1...)",
		Domain:           "files",
		Capability:       t.Capability(),
		Version:          "1.0",
		SupportsSingle:   true,
		SupportsBatch:    true,
		InputExtensions:  []string{"*"},
		OutputExtensions: []string{ageFileExtension},
		RuntimeDeps:      []string{},
		Tags:             []string{"encrypt", "age", "files", "privacy", "passphrase", "x25519"},
		ResourceClass:    "io",
	}
}

func (t *EncryptTool) RuntimeState(_ context.Context) models.ToolRuntimeState {
	return models.ToolRuntimeState{Status: "enabled", Healthy: true}
}

func (t *EncryptTool) Validate(ctx context.Context, req models.JobRequest) *models.JobError {
	_, planErr := t.Plan(ctx, req)
	return planErr
}

type encryptRequest struct {
	inputPaths []string
	outputDir  string
	mode       string
	password   string
	recipient  string
}

func parseEncryptRequest(req models.JobRequest) (encryptRequest, *models.JobError) {
	if modeErr := cryptoInputMode(req, ErrorCodeEncryptOptionInvalid); modeErr != nil {
		return encryptRequest{}, modeErr
	}
	if len(req.InputPaths) == 0 {
		return encryptRequest{}, models.NewCanonicalJobError(ErrorCodeEncryptInputRequired, "Choose at least one file to encrypt.", nil)
	}
	if req.Mode == "single" && len(req.InputPaths) != 1 {
		return encryptRequest{}, models.NewCanonicalJobError(ErrorCodeEncryptInputRequired, "single mode requires exactly one file", nil)
	}

	inputPaths := make([]string, 0, len(req.InputPaths))
	for _, rawPath := range req.InputPaths {
		trimmed := strings.TrimSpace(rawPath)
		if trimmed == "" {
			return encryptRequest{}, models.NewCanonicalJobError(ErrorCodeEncryptInputRequired, "inputPaths contains an empty entry", nil)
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

	mode := strings.ToLower(strings.TrimSpace(optionString(req.Options, encryptOptionMode)))
	if mode == "" {
		mode = encryptModePassphrase
	}
	if mode != encryptModePassphrase && mode != encryptModeRecipient {
		return encryptRequest{}, models.NewCanonicalJobError(
			ErrorCodeEncryptModeInvalid,
			"options.mode must be passphrase or recipient",
			map[string]any{"mode": mode},
		)
	}

	password, passwordPresent, passwordErr := cryptoStringOption(req.Options, encryptOptionPassword, ErrorCodeEncryptOptionInvalid)
	if passwordErr != nil {
		return encryptRequest{}, passwordErr
	}
	recipientRaw, recipientPresent, recipientErr := cryptoStringOption(req.Options, encryptOptionRecipient, ErrorCodeEncryptOptionInvalid)
	if recipientErr != nil {
		return encryptRequest{}, recipientErr
	}
	recipient := strings.TrimSpace(recipientRaw)

	switch mode {
	case encryptModePassphrase:
		if !passwordPresent || len(password) == 0 {
			return encryptRequest{}, models.NewCanonicalJobError(ErrorCodeEncryptPasswordRequired, "options.password is required for passphrase mode", nil)
		}
		if recipientPresent && recipient != "" {
			return encryptRequest{}, models.NewCanonicalJobError(ErrorCodeEncryptOptionInvalid, "options.recipient is only supported in recipient mode", nil)
		}
	case encryptModeRecipient:
		if !recipientPresent || recipient == "" {
			return encryptRequest{}, models.NewCanonicalJobError(ErrorCodeEncryptRecipientRequired, "options.recipient is required for recipient mode", nil)
		}
		if _, parseErr := age.ParseX25519Recipient(recipient); parseErr != nil {
			return encryptRequest{}, models.NewCanonicalJobError(ErrorCodeEncryptRecipientInvalid, "options.recipient must be a valid age X25519 public key (age1...)", nil)
		}
		if passwordPresent && password != "" {
			return encryptRequest{}, models.NewCanonicalJobError(ErrorCodeEncryptOptionInvalid, "options.password is only supported in passphrase mode", nil)
		}
	}

	return encryptRequest{
		inputPaths: inputPaths,
		outputDir:  outputDir,
		mode:       mode,
		password:   password,
		recipient:  recipient,
	}, nil
}

func encryptOutputDirFor(req encryptRequest, inputPath string) string {
	if req.outputDir != "" {
		return req.outputDir
	}

	return filepath.Dir(inputPath)
}

func (t *EncryptTool) Plan(_ context.Context, req models.JobRequest) (models.PlanJobResponse, *models.JobError) {
	plan := models.PlanJobResponse{Outputs: []models.PlannedOutput{}}
	parsed, parseErr := parseEncryptRequest(req)
	if parseErr != nil {
		return encryptPlanFailure(plan, nil, parseErr)
	}

	if parsed.outputDir != "" {
		if dirErr := validateCryptoOutputDir(parsed.outputDir); dirErr != nil {
			return encryptPlanFailure(plan, encryptEffectiveOptions(parsed.mode, parsed.recipient), models.NewCanonicalJobError(
				ErrorCodeEncryptOutputDirInvalid,
				fmt.Sprintf("%s is not a usable output folder", filepath.Base(parsed.outputDir)),
				map[string]any{"outputDir": parsed.outputDir},
			))
		}
	}

	for _, inputPath := range parsed.inputPaths {
		info, statErr := os.Stat(inputPath)
		if statErr != nil {
			code := ErrorCodeEncryptInputInvalid
			message := fmt.Sprintf("%s cannot be accessed", filepath.Base(inputPath))
			if errors.Is(statErr, os.ErrNotExist) {
				code = ErrorCodeEncryptInputNotFound
				message = fmt.Sprintf("%s was not found", filepath.Base(inputPath))
			}
			return encryptPlanFailure(plan, encryptEffectiveOptions(parsed.mode, parsed.recipient), models.NewCanonicalJobError(
				code,
				message,
				map[string]any{"inputPath": inputPath},
			))
		}
		if info.IsDir() || !info.Mode().IsRegular() {
			return encryptPlanFailure(plan, encryptEffectiveOptions(parsed.mode, parsed.recipient), models.NewCanonicalJobError(
				ErrorCodeEncryptInputInvalid,
				fmt.Sprintf("%s is not a regular file", filepath.Base(inputPath)),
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
		planned := agePlannedEncryptOutput(inputPath, encryptOutputDirFor(parsed, inputPath), used)
		outputs = append(outputs, planned)
		warnings = append(warnings, planned.Warnings...)
	}
	if parsed.mode == encryptModePassphrase {
		warnings = append(warnings, "There is no password recovery: if the passphrase is lost, the encrypted file cannot be opened.")
	} else {
		warnings = append(warnings, "Keep the matching age identity file safe: without it, the encrypted file cannot be opened.")
	}
	warnings = append(warnings, "age encrypts file contents only; file names and sizes stay visible.")

	plan.Success = true
	plan.Message = encryptPlanMessage(len(outputs))
	plan.Outputs = outputs
	plan.Warnings = warnings
	plan.EffectiveOptions = encryptEffectiveOptions(parsed.mode, parsed.recipient)

	return plan, nil
}

func encryptEffectiveOptions(mode, recipient string) map[string]any {
	effective := map[string]any{encryptOptionMode: mode}
	if mode == encryptModeRecipient {
		effective[encryptOptionRecipient] = recipient
	}

	return effective
}

func encryptPlanMessage(count int) string {
	if count == 1 {
		return "Ready to encrypt 1 file."
	}

	return fmt.Sprintf("Ready to encrypt %d files.", count)
}

func encryptPlanFailure(plan models.PlanJobResponse, effective map[string]any, jobErr *models.JobError) (models.PlanJobResponse, *models.JobError) {
	plan.Success = false
	plan.Message = jobErr.Message
	plan.Error = jobErr
	if effective != nil {
		plan.EffectiveOptions = effective
	}

	return plan, jobErr
}

func (t *EncryptTool) ExecutePlan(ctx context.Context, req models.JobRequest, plan models.PlanJobResponse, onProgress func(models.JobProgress)) ([]models.JobResultItem, *models.JobError) {
	parsed, parseErr := parseEncryptRequest(req)
	if parseErr != nil {
		return nil, parseErr
	}

	var baseRecipient age.Recipient
	if parsed.mode == encryptModePassphrase {
		created, err := age.NewScryptRecipient(parsed.password)
		if err != nil {
			return nil, models.NewCanonicalJobError(ErrorCodeEncryptPasswordRequired, "options.password is required for passphrase mode", nil)
		}
		baseRecipient = created
	} else {
		created, err := age.ParseX25519Recipient(parsed.recipient)
		if err != nil {
			return nil, models.NewCanonicalJobError(ErrorCodeEncryptRecipientInvalid, "options.recipient must be a valid age X25519 public key (age1...)", nil)
		}
		baseRecipient = created
	}

	items := make([]models.JobResultItem, 0, len(plan.Outputs))
	total := len(plan.Outputs)
	for index, planned := range plan.Outputs {
		if ctx != nil && ctx.Err() != nil {
			return items, models.NewCanonicalJobError(ErrorCodeEncryptCancelled, ctx.Err().Error(), nil)
		}
		item := executeEncryptItem(ctx, planned, parsed, baseRecipient)
		items = append(items, item)
		if ctx != nil && ctx.Err() != nil {
			return items, models.NewCanonicalJobError(ErrorCodeEncryptCancelled, ctx.Err().Error(), nil)
		}
		if onProgress != nil {
			onProgress(models.JobProgress{
				Current: index + 1,
				Total:   total,
				Stage:   "encrypting",
				Message: fmt.Sprintf("Encrypting %s", filepath.Base(planned.InputPath)),
			})
		}
	}

	if first := firstEncryptItemError(items); first != nil {
		return items, first
	}

	return items, nil
}

func executeEncryptItem(ctx context.Context, planned models.PlannedOutput, parsed encryptRequest, baseRecipient age.Recipient) models.JobResultItem {
	fail := func(jobErr *models.JobError) models.JobResultItem {
		return models.JobResultItem{
			InputPath:  planned.InputPath,
			OutputPath: planned.OutputPath,
			Success:    false,
			Message:    jobErr.Message,
			Error:      jobErr,
			Details:    map[string]any{"mode": parsed.mode},
		}
	}

	if planned.OutputPath == "" {
		return fail(models.NewCanonicalJobError(ErrorCodeEncryptExecution, "the plan has no output path; plan the job again", map[string]any{"inputPath": planned.InputPath}))
	}
	if filepath.Clean(planned.OutputPath) == filepath.Clean(planned.InputPath) {
		return fail(models.NewCanonicalJobError(ErrorCodeEncryptExecution, "the output path would overwrite the input file", map[string]any{"inputPath": planned.InputPath, "outputPath": planned.OutputPath}))
	}

	source, openErr := os.Open(planned.InputPath)
	if openErr != nil {
		if errors.Is(openErr, os.ErrNotExist) {
			return fail(models.NewCanonicalJobError(ErrorCodeEncryptInputNotFound, fmt.Sprintf("%s was not found", filepath.Base(planned.InputPath)), map[string]any{"inputPath": planned.InputPath}))
		}
		return fail(models.NewCanonicalJobError(ErrorCodeEncryptExecution, fmt.Sprintf("%s could not be opened", filepath.Base(planned.InputPath)), map[string]any{"inputPath": planned.InputPath, "reason": openErr.Error()}))
	}
	defer source.Close()
	inputInfo, statErr := source.Stat()
	if statErr != nil || !inputInfo.Mode().IsRegular() {
		return fail(models.NewCanonicalJobError(ErrorCodeEncryptInputInvalid, fmt.Sprintf("%s is not a regular file", filepath.Base(planned.InputPath)), map[string]any{"inputPath": planned.InputPath}))
	}

	targetDir := filepath.Dir(planned.OutputPath)
	staged, createErr := os.CreateTemp(targetDir, cryptoTempPattern)
	if createErr != nil {
		return fail(models.NewCanonicalJobError(ErrorCodeEncryptOutputDirInvalid, fmt.Sprintf("%s is not a writable output folder", filepath.Base(targetDir)), map[string]any{"outputDir": targetDir, "reason": createErr.Error()}))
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

	recorder := &recordingRecipient{inner: baseRecipient}
	writer, encryptErr := age.Encrypt(staged, recorder)
	if encryptErr != nil {
		return fail(models.NewCanonicalJobError(ErrorCodeEncryptExecution, fmt.Sprintf("%s could not be encrypted", filepath.Base(planned.InputPath)), map[string]any{"inputPath": planned.InputPath, "reason": encryptErr.Error()}))
	}

	buf := make([]byte, cryptoCopyWeight)
	plainBytes, copyErr := copyWithContext(ctx, writer, source, buf)
	if copyErr != nil {
		_ = writer.Close()
		if ctx != nil && ctx.Err() != nil {
			return fail(models.NewCanonicalJobError(ErrorCodeEncryptCancelled, ctx.Err().Error(), map[string]any{"inputPath": planned.InputPath, "bytesRead": plainBytes}))
		}
		return fail(models.NewCanonicalJobError(ErrorCodeEncryptExecution, fmt.Sprintf("%s could not be encrypted", filepath.Base(planned.InputPath)), map[string]any{"inputPath": planned.InputPath, "reason": copyErr.Error()}))
	}
	if closeErr := writer.Close(); closeErr != nil {
		return fail(models.NewCanonicalJobError(ErrorCodeEncryptExecution, fmt.Sprintf("%s could not be encrypted", filepath.Base(planned.InputPath)), map[string]any{"inputPath": planned.InputPath, "reason": closeErr.Error()}))
	}

	if len(recorder.fileKey) == 0 {
		return fail(models.NewCanonicalJobError(ErrorCodeEncryptVerifyFailed, fmt.Sprintf("%s could not be verified after encryption", filepath.Base(planned.InputPath)), map[string]any{"inputPath": planned.InputPath}))
	}
	if syncErr := staged.Sync(); syncErr != nil {
		return fail(models.NewCanonicalJobError(ErrorCodeEncryptExecution, fmt.Sprintf("%s could not be written", filepath.Base(planned.OutputPath)), map[string]any{"outputPath": planned.OutputPath, "reason": syncErr.Error()}))
	}
	if chmodErr := staged.Chmod(stageFilePermissions(inputInfo)); chmodErr != nil {
		return fail(models.NewCanonicalJobError(ErrorCodeEncryptExecution, fmt.Sprintf("%s could not be written", filepath.Base(planned.OutputPath)), map[string]any{"outputPath": planned.OutputPath, "reason": chmodErr.Error()}))
	}
	if closeErr := staged.Close(); closeErr != nil {
		stagedClosed = true
		return fail(models.NewCanonicalJobError(ErrorCodeEncryptExecution, fmt.Sprintf("%s could not be written", filepath.Base(planned.OutputPath)), map[string]any{"outputPath": planned.OutputPath, "reason": closeErr.Error()}))
	}
	stagedClosed = true

	// Prove the written ciphertext decrypts back to the exact plaintext byte
	// count before publishing it. The file key only lives in memory.
	verifyFile, verifyOpenErr := os.Open(stagedPath)
	if verifyOpenErr != nil {
		return fail(models.NewCanonicalJobError(ErrorCodeEncryptVerifyFailed, fmt.Sprintf("%s could not be verified after encryption", filepath.Base(planned.OutputPath)), map[string]any{"outputPath": planned.OutputPath}))
	}
	verifyReader, decryptErr := age.Decrypt(verifyFile, age.NewInjectedFileKeyIdentity(recorder.fileKey))
	if decryptErr != nil {
		_ = verifyFile.Close()
		return fail(models.NewCanonicalJobError(ErrorCodeEncryptVerifyFailed, fmt.Sprintf("%s could not be verified after encryption", filepath.Base(planned.OutputPath)), map[string]any{"outputPath": planned.OutputPath}))
	}
	verifiedBytes, verifyCopyErr := copyWithContext(ctx, io.Discard, verifyReader, buf)
	_ = verifyFile.Close()
	if verifyCopyErr != nil {
		if ctx != nil && ctx.Err() != nil {
			return fail(models.NewCanonicalJobError(ErrorCodeEncryptCancelled, ctx.Err().Error(), map[string]any{"inputPath": planned.InputPath}))
		}
		return fail(models.NewCanonicalJobError(ErrorCodeEncryptVerifyFailed, fmt.Sprintf("%s could not be verified after encryption", filepath.Base(planned.OutputPath)), map[string]any{"outputPath": planned.OutputPath}))
	}
	if verifiedBytes != plainBytes {
		return fail(models.NewCanonicalJobError(ErrorCodeEncryptVerifyFailed, fmt.Sprintf("%s did not decrypt back to the input size", filepath.Base(planned.OutputPath)), map[string]any{"outputPath": planned.OutputPath}))
	}

	if publishErr := publishStagedFile(stagedPath, planned.OutputPath); publishErr != nil {
		if errors.Is(publishErr, os.ErrExist) {
			return fail(models.NewCanonicalJobError(ErrorCodeEncryptOutputExists, fmt.Sprintf("%s already exists; nothing was overwritten", filepath.Base(planned.OutputPath)), map[string]any{"outputPath": planned.OutputPath}))
		}
		return fail(models.NewCanonicalJobError(ErrorCodeEncryptExecution, fmt.Sprintf("%s could not be published", filepath.Base(planned.OutputPath)), map[string]any{"outputPath": planned.OutputPath, "reason": publishErr.Error()}))
	}
	stagedPublished = true

	outputInfo, outputStatErr := os.Stat(planned.OutputPath)
	if outputStatErr != nil || outputInfo.Size() <= 0 {
		_ = os.Remove(planned.OutputPath)
		return fail(models.NewCanonicalJobError(ErrorCodeEncryptVerifyFailed, fmt.Sprintf("%s is missing or empty after publishing", filepath.Base(planned.OutputPath)), map[string]any{"outputPath": planned.OutputPath}))
	}

	return models.JobResultItem{
		InputPath:   planned.InputPath,
		OutputPath:  planned.OutputPath,
		Outputs:     []string{planned.OutputPath},
		OutputCount: 1,
		Success:     true,
		Message:     fmt.Sprintf("Encrypted to %s", filepath.Base(planned.OutputPath)),
		Details: map[string]any{
			"mode":       parsed.mode,
			"sizeBytes":  plainBytes,
			"outputSize": outputInfo.Size(),
			"verified":   true,
		},
	}
}

func firstEncryptItemError(items []models.JobResultItem) *models.JobError {
	for _, item := range items {
		if !item.Success && item.Error != nil {
			return item.Error
		}
	}

	return nil
}
