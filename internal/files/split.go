package files

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math"
	"os"
	"path/filepath"
	"reflect"
	"strconv"
	"strings"

	"fileforge-desktop/internal/models"
	"fileforge-desktop/internal/outputplan"
	"fileforge-desktop/internal/platform/fsx"
)

const (
	splitOptionPartSizeBytes = "partSizeBytes"

	// Split part-size bounds and default. The UI works in KB/MB but the
	// backend contract is always bytes.
	splitMinPartSizeBytes     int64 = 1024
	splitMaxPartSizeBytes     int64 = 8 << 30
	splitDefaultPartSizeBytes int64 = 16 << 20

	// splitMaxParts bounds one split job so a hostile or mistaken 1 KiB part
	// size on a huge file is refused at plan time.
	splitMaxParts  = 10_000
	splitMaxInputs = 100

	splitCopyBufferBytes = 1 << 20

	splitOutputKindDirectory = "directory"

	// The manifest format id and version make a parts manifest self-describing
	// without ever changing the file name.
	splitManifestFormat  = "fileforge-split-parts"
	splitManifestVersion = 1

	splitManifestSeparator = ".parts.json"
	splitPartMarker        = ".part"

	// ErrorCodeSplit* are the stable detail codes of the split tool.
	ErrorCodeSplitInputRequired    = "FILES_SPLIT_INPUT_REQUIRED"
	ErrorCodeSplitInputNotFound    = "FILES_SPLIT_INPUT_NOT_FOUND"
	ErrorCodeSplitInputSymlink     = "FILES_SPLIT_INPUT_SYMLINK"
	ErrorCodeSplitInputDirectory   = "FILES_SPLIT_INPUT_DIRECTORY"
	ErrorCodeSplitInputInvalid     = "FILES_SPLIT_INPUT_INVALID"
	ErrorCodeSplitInputLimit       = "FILES_SPLIT_INPUT_LIMIT"
	ErrorCodeSplitOptionInvalid    = "FILES_SPLIT_OPTION_INVALID"
	ErrorCodeSplitPartSizeInvalid  = "FILES_SPLIT_PART_SIZE_INVALID"
	ErrorCodeSplitPartSizeTooSmall = "FILES_SPLIT_PART_SIZE_TOO_SMALL"
	ErrorCodeSplitPartSizeTooLarge = "FILES_SPLIT_PART_SIZE_TOO_LARGE"
	ErrorCodeSplitTooManyParts     = "FILES_SPLIT_TOO_MANY_PARTS"
	ErrorCodeSplitOutputDirInvalid = "FILES_SPLIT_OUTPUT_DIR_INVALID"
	ErrorCodeSplitOutputExists     = "FILES_SPLIT_OUTPUT_EXISTS"
	ErrorCodeSplitInputError       = "FILES_SPLIT_INPUT_ERROR"
	ErrorCodeSplitWriteFailed      = "FILES_SPLIT_WRITE_FAILED"
	ErrorCodeSplitBatchItem        = "FILES_SPLIT_BATCH_ITEM"
	ErrorCodeSplitExecution        = "FILES_SPLIT_EXECUTION"
	ErrorCodeSplitVerifyFailed     = "FILES_SPLIT_VERIFY_FAILED"
	ErrorCodeSplitCancelled        = "FILES_SPLIT_CANCELLED"
	ErrorCodeSplitSourceChanged    = "FILES_SPLIT_SOURCE_CHANGED"
)

// SplitError is the typed failure shape the split tool maps to a JobError.
type SplitError struct {
	Code    string
	Message string
	Details map[string]any
}

func (e *SplitError) Error() string {
	if e == nil {
		return ""
	}

	return e.Message
}

func splitError(code, message string, details map[string]any) *SplitError {
	return &SplitError{Code: code, Message: message, Details: details}
}

func splitJobError(err *SplitError) *models.JobError {
	if err == nil {
		return nil
	}

	return models.NewCanonicalJobError(err.Code, err.Message, err.Details)
}

// SplitManifestPart is one part file entry in a split manifest.
type SplitManifestPart struct {
	Name      string `json:"name"`
	SizeBytes int64  `json:"sizeBytes"`
}

// SplitManifest is the deterministic JSON manifest written beside the parts.
type SplitManifest struct {
	Format        string              `json:"format"`
	Version       int                 `json:"version"`
	OriginalName  string              `json:"originalName"`
	SizeBytes     int64               `json:"sizeBytes"`
	SHA256        string              `json:"sha256"`
	PartSizeBytes int64               `json:"partSizeBytes"`
	PartCount     int                 `json:"partCount"`
	Parts         []SplitManifestPart `json:"parts"`
}

type splitRequest struct {
	partSizeBytes int64
	inputPaths    []string
	outputDir     string
}

type splitInput struct {
	path          string
	sizeBytes     int64
	partCount     int
	targetDir     string
	outputDirBase string
}

type splitOutcome struct {
	partCount int
	sizeBytes int64
	sha256    string
}

// splitPlan resolves one collision-safe output directory per input without
// writing anything. Each directory holds the numbered parts and the manifest.
func splitPlan(req models.JobRequest) (models.PlanJobResponse, *models.JobError) {
	plan := models.PlanJobResponse{Outputs: []models.PlannedOutput{}}

	parsed, parseErr := splitRequestFrom(req)
	if parseErr != nil {
		return splitPlanFailure(plan, splitJobError(parseErr))
	}

	inputs := make([]splitInput, 0, len(parsed.inputPaths))
	validatedDirs := make(map[string]struct{}, 2)

	for _, inputPath := range parsed.inputPaths {
		info, inputErr := splitInspectInput(inputPath)
		if inputErr != nil {
			return splitPlanFailure(plan, splitJobError(inputErr))
		}

		partCount := splitPartCount(info.Size(), parsed.partSizeBytes)
		if partCount > splitMaxParts {
			return splitPlanFailure(plan, splitJobError(splitError(
				ErrorCodeSplitTooManyParts,
				fmt.Sprintf(
					"%s would need %d parts at %s per part; the limit is %d parts",
					filepath.Base(inputPath),
					partCount,
					formatBytesShort(parsed.partSizeBytes),
					splitMaxParts,
				),
				map[string]any{
					"inputPath":     inputPath,
					"partCount":     partCount,
					"limit":         splitMaxParts,
					"partSizeBytes": parsed.partSizeBytes,
					"sizeBytes":     info.Size(),
				},
			)))
		}

		targetDir := parsed.outputDir
		if targetDir == "" {
			targetDir = filepath.Dir(inputPath)
		}
		targetDir = filepath.Clean(targetDir)
		if _, checked := validatedDirs[targetDir]; !checked {
			if dirErr := splitValidateOutputDir(targetDir); dirErr != nil {
				return splitPlanFailure(plan, splitJobError(dirErr))
			}
			validatedDirs[targetDir] = struct{}{}
		}

		inputs = append(inputs, splitInput{
			path:          inputPath,
			sizeBytes:     info.Size(),
			partCount:     partCount,
			targetDir:     targetDir,
			outputDirBase: splitStemFor(inputPath) + "_parts",
		})
	}

	used := outputplan.ReserveInputPaths(parsed.inputPaths)
	outputs := make([]models.PlannedOutput, 0, len(inputs))
	warnings := make([]string, 0)
	totalParts := 0
	for _, input := range inputs {
		totalParts += input.partCount
		outputPath, adjusted := outputplan.UniqueDirPath(input.targetDir, input.outputDirBase, used)
		planned := models.PlannedOutput{
			InputPath:   input.path,
			OutputPath:  outputPath,
			OutputKind:  splitOutputKindDirectory,
			OutputCount: input.partCount + 1,
			Adjusted:    adjusted,
		}
		if adjusted {
			planned.Warnings = append(planned.Warnings, fmt.Sprintf(
				"%s already exists. Saving as %s.",
				input.outputDirBase, filepath.Base(outputPath),
			))
			warnings = append(warnings, planned.Warnings...)
		}
		outputs = append(outputs, planned)
	}

	plan.Success = true
	plan.Message = splitPlanMessage(len(inputs), totalParts)
	plan.Outputs = outputs
	plan.Warnings = warnings
	plan.EffectiveOptions = map[string]any{
		splitOptionPartSizeBytes: parsed.partSizeBytes,
	}

	return plan, nil
}

func splitRequestFrom(req models.JobRequest) (splitRequest, *SplitError) {
	mode := strings.TrimSpace(req.Mode)
	if mode != "single" && mode != "batch" {
		return splitRequest{}, splitError(ErrorCodeSplitOptionInvalid, "mode must be single or batch", map[string]any{"mode": req.Mode})
	}
	if len(req.InputPaths) == 0 {
		return splitRequest{}, splitError(ErrorCodeSplitInputRequired, "Choose at least one file to split.", nil)
	}
	if mode == "single" && len(req.InputPaths) != 1 {
		return splitRequest{}, splitError(ErrorCodeSplitOptionInvalid, "single mode requires exactly one file", map[string]any{"count": len(req.InputPaths)})
	}
	if len(req.InputPaths) > splitMaxInputs {
		return splitRequest{}, splitError(
			ErrorCodeSplitInputLimit,
			fmt.Sprintf("a split job accepts at most %d files", splitMaxInputs),
			map[string]any{"count": len(req.InputPaths), "limit": splitMaxInputs},
		)
	}

	inputPaths := make([]string, 0, len(req.InputPaths))
	for _, rawPath := range req.InputPaths {
		trimmed := strings.TrimSpace(rawPath)
		if trimmed == "" {
			return splitRequest{}, splitError(ErrorCodeSplitInputRequired, "inputPaths contains an empty entry", nil)
		}
		inputPaths = append(inputPaths, trimmed)
	}

	partSizeBytes, partSizeErr := splitPartSizeOption(req.Options)
	if partSizeErr != nil {
		return splitRequest{}, partSizeErr
	}

	outputDir := strings.TrimSpace(req.OutputDir)
	if outputDir == "" {
		outputDir = optionString(req.Options, "outputDir")
	}
	if outputDir != "" {
		outputDir = filepath.Clean(outputDir)
	}

	return splitRequest{
		partSizeBytes: partSizeBytes,
		inputPaths:    inputPaths,
		outputDir:     outputDir,
	}, nil
}

func splitPartSizeOption(options map[string]any) (int64, *SplitError) {
	if options == nil {
		return splitDefaultPartSizeBytes, nil
	}
	raw, present := options[splitOptionPartSizeBytes]
	if !present || raw == nil {
		return splitDefaultPartSizeBytes, nil
	}

	var value int64
	switch typed := raw.(type) {
	case int:
		value = int64(typed)
	case int32:
		value = int64(typed)
	case int64:
		value = typed
	case float64:
		if math.IsNaN(typed) || math.IsInf(typed, 0) || typed != math.Trunc(typed) {
			return 0, splitError(ErrorCodeSplitPartSizeInvalid, "options.partSizeBytes must be a whole number of bytes", nil)
		}
		if typed > float64(math.MaxInt64) || typed < float64(math.MinInt64) {
			return 0, splitError(ErrorCodeSplitPartSizeInvalid, "options.partSizeBytes is out of range", nil)
		}
		value = int64(typed)
	default:
		return 0, splitError(ErrorCodeSplitPartSizeInvalid, "options.partSizeBytes must be a whole number of bytes", nil)
	}

	if value < splitMinPartSizeBytes {
		return 0, splitError(
			ErrorCodeSplitPartSizeTooSmall,
			fmt.Sprintf("options.partSizeBytes must be at least %d bytes (1 KiB)", splitMinPartSizeBytes),
			map[string]any{"partSizeBytes": value, "minBytes": splitMinPartSizeBytes},
		)
	}
	if value > splitMaxPartSizeBytes {
		return 0, splitError(
			ErrorCodeSplitPartSizeTooLarge,
			fmt.Sprintf("options.partSizeBytes must be at most %d bytes (8 GiB)", splitMaxPartSizeBytes),
			map[string]any{"partSizeBytes": value, "maxBytes": splitMaxPartSizeBytes},
		)
	}

	return value, nil
}

func splitInspectInput(inputPath string) (os.FileInfo, *SplitError) {
	info, err := os.Lstat(inputPath)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return nil, splitError(
				ErrorCodeSplitInputNotFound,
				fmt.Sprintf("%s was not found", filepath.Base(inputPath)),
				map[string]any{"inputPath": inputPath},
			)
		}

		return nil, splitError(
			ErrorCodeSplitInputInvalid,
			fmt.Sprintf("%s could not be accessed", filepath.Base(inputPath)),
			map[string]any{"inputPath": inputPath, "reason": err.Error()},
		)
	}
	if info.Mode()&os.ModeSymlink != 0 {
		return nil, splitError(
			ErrorCodeSplitInputSymlink,
			fmt.Sprintf("%s is a symbolic link; split refuses to follow links", filepath.Base(inputPath)),
			map[string]any{"inputPath": inputPath},
		)
	}
	if info.IsDir() {
		return nil, splitError(
			ErrorCodeSplitInputDirectory,
			fmt.Sprintf("%s is a directory; split only accepts regular files", filepath.Base(inputPath)),
			map[string]any{"inputPath": inputPath},
		)
	}
	if !info.Mode().IsRegular() {
		return nil, splitError(
			ErrorCodeSplitInputInvalid,
			fmt.Sprintf("%s is not a regular file", filepath.Base(inputPath)),
			map[string]any{"inputPath": inputPath},
		)
	}

	return info, nil
}

// splitPartCount returns at least one part even for an empty file, so joining
// the parts always reproduces the original (including an empty file).
func splitPartCount(sizeBytes, partSizeBytes int64) int {
	if sizeBytes <= 0 {
		return 1
	}
	parts := (sizeBytes + partSizeBytes - 1) / partSizeBytes
	if parts < 1 {
		return 1
	}

	return int(parts)
}

// splitPartWidth uses at least three digits and widens when the part count
// needs more, so lexical order always matches numeric order.
func splitPartWidth(partCount int) int {
	digits := len(strconv.Itoa(partCount))
	if digits < 3 {
		return 3
	}

	return digits
}

func splitPartName(stem string, index, width int) string {
	return fmt.Sprintf("%s%s%0*d", stem, splitPartMarker, width, index)
}

func splitManifestName(stem string) string {
	return stem + splitManifestSeparator
}

// splitStemFor strips one extension (plus common double extensions) from the
// input base name, keeping bare dotfiles intact.
func splitStemFor(inputPath string) string {
	name := filepath.Base(strings.TrimSpace(inputPath))
	if name == "" || name == "." || name == "/" {
		return "file"
	}
	lower := strings.ToLower(name)
	for _, suffix := range []string{".tar.gz", ".tar.bz2", ".tar.xz", ".tgz"} {
		if strings.HasSuffix(lower, suffix) && len(name) > len(suffix) {
			stem := name[:len(name)-len(suffix)]
			if stem != "" && stem != "." && stem != ".." {
				return stem
			}
		}
	}
	if strings.HasPrefix(name, ".") && strings.Count(name, ".") == 1 {
		if name == "." || name == ".." {
			return "file"
		}
		return name
	}
	stem := strings.TrimSuffix(name, filepath.Ext(name))
	if stem == "" || stem == "." || stem == ".." {
		return "file"
	}

	return stem
}

func splitValidateOutputDir(dir string) *SplitError {
	info, err := os.Stat(dir)
	if err != nil || !info.IsDir() {
		return splitError(
			ErrorCodeSplitOutputDirInvalid,
			fmt.Sprintf("%s is not a usable output folder", filepath.Base(dir)),
			map[string]any{"outputDir": dir},
		)
	}
	if probeErr := fsx.WriteProbe(dir); probeErr != nil {
		return splitError(
			ErrorCodeSplitOutputDirInvalid,
			fmt.Sprintf("%s is not writable", filepath.Base(dir)),
			map[string]any{"outputDir": dir},
		)
	}

	return nil
}

func splitPlanMessage(fileCount, totalParts int) string {
	if fileCount == 1 {
		return fmt.Sprintf("Ready to split 1 file into %d %s.", totalParts, pluralizePart(totalParts))
	}

	return fmt.Sprintf("Ready to split %d files into %d parts.", fileCount, totalParts)
}

func pluralizePart(count int) string {
	if count == 1 {
		return "part"
	}

	return "parts"
}

func splitPlanFailure(plan models.PlanJobResponse, jobErr *models.JobError) (models.PlanJobResponse, *models.JobError) {
	plan.Success = false
	plan.Message = jobErr.Message
	plan.Error = jobErr

	return plan, jobErr
}

func splitExecutePlan(ctx context.Context, req models.JobRequest, plan models.PlanJobResponse, onProgress func(models.JobProgress)) ([]models.JobResultItem, *models.JobError) {
	parsed, parseErr := splitRequestFrom(req)
	if parseErr != nil {
		return nil, splitJobError(parseErr)
	}
	partSizeBytes := splitPartSizeFromPlan(plan.EffectiveOptions, parsed.partSizeBytes)

	items := make([]models.JobResultItem, 0, len(plan.Outputs))
	fileErrors := make([]map[string]any, 0)
	total := len(plan.Outputs)

	for index, planned := range plan.Outputs {
		if ctxErr := ctx.Err(); ctxErr != nil {
			return items, splitJobError(splitError(ErrorCodeSplitCancelled, ctxErr.Error(), nil))
		}

		item := executeSplitItem(ctx, planned, partSizeBytes)
		items = append(items, item)
		if !item.Success && item.Error != nil {
			fileErrors = append(fileErrors, map[string]any{
				"path":    item.InputPath,
				"code":    item.Error.DetailCode,
				"message": item.Error.Message,
			})
		}
		if ctxErr := ctx.Err(); ctxErr != nil {
			return items, splitJobError(splitError(ErrorCodeSplitCancelled, ctxErr.Error(), nil))
		}
		if onProgress != nil {
			onProgress(models.JobProgress{
				Current: index + 1,
				Total:   total,
				Stage:   "split",
				Message: fmt.Sprintf("Splitting %s", filepath.Base(planned.InputPath)),
			})
		}
	}

	if len(fileErrors) > 0 {
		if len(plan.Outputs) == 1 {
			if first := firstSplitItemError(items); first != nil {
				return items, first
			}
		}

		return items, models.NewCanonicalJobError(ErrorCodeSplitBatchItem, "one or more files failed to split", map[string]any{
			"fileErrors": fileErrors,
		})
	}

	return items, nil
}

// splitPartSizeFromPlan prefers the effective option resolved by Plan so the
// executor can never disagree with the preview.
func splitPartSizeFromPlan(effective map[string]any, fallback int64) int64 {
	if effective == nil {
		return fallback
	}
	raw, exists := effective[splitOptionPartSizeBytes]
	if !exists || raw == nil {
		return fallback
	}

	var value int64
	switch typed := raw.(type) {
	case int:
		value = int64(typed)
	case int32:
		value = int64(typed)
	case int64:
		value = typed
	case float64:
		if math.IsNaN(typed) || math.IsInf(typed, 0) || typed != math.Trunc(typed) {
			return fallback
		}
		value = int64(typed)
	default:
		return fallback
	}
	if value < splitMinPartSizeBytes || value > splitMaxPartSizeBytes {
		return fallback
	}

	return value
}

func executeSplitItem(ctx context.Context, planned models.PlannedOutput, partSizeBytes int64) models.JobResultItem {
	fail := func(jobErr *models.JobError) models.JobResultItem {
		return models.JobResultItem{
			InputPath:  planned.InputPath,
			OutputPath: planned.OutputPath,
			Success:    false,
			Message:    jobErr.Message,
			Error:      jobErr,
		}
	}

	if strings.TrimSpace(planned.OutputPath) == "" {
		return fail(splitJobError(splitError(ErrorCodeSplitOptionInvalid, "the plan does not name an output folder", map[string]any{"inputPath": planned.InputPath})))
	}
	if strings.TrimSpace(planned.InputPath) == "" {
		return fail(splitJobError(splitError(ErrorCodeSplitInputRequired, "the plan does not name an input file", nil)))
	}

	inputInfo, inputErr := splitInspectInput(planned.InputPath)
	if inputErr != nil {
		return fail(splitJobError(inputErr))
	}
	partCount := splitPartCount(inputInfo.Size(), partSizeBytes)
	if partCount > splitMaxParts {
		return fail(splitJobError(splitError(
			ErrorCodeSplitTooManyParts,
			fmt.Sprintf(
				"%s would need %d parts at %s per part; the limit is %d parts",
				filepath.Base(planned.InputPath),
				partCount,
				formatBytesShort(partSizeBytes),
				splitMaxParts,
			),
			map[string]any{
				"inputPath":     planned.InputPath,
				"partCount":     partCount,
				"limit":         splitMaxParts,
				"partSizeBytes": partSizeBytes,
				"sizeBytes":     inputInfo.Size(),
			},
		)))
	}

	if _, statErr := os.Lstat(planned.OutputPath); statErr == nil {
		return fail(splitJobError(splitError(
			ErrorCodeSplitOutputExists,
			fmt.Sprintf("%s already exists; nothing was overwritten", filepath.Base(planned.OutputPath)),
			map[string]any{"outputPath": planned.OutputPath},
		)))
	} else if !errors.Is(statErr, os.ErrNotExist) {
		return fail(splitJobError(splitError(
			ErrorCodeSplitOutputDirInvalid,
			fmt.Sprintf("%s is not a usable output folder", filepath.Base(filepath.Dir(planned.OutputPath))),
			map[string]any{"outputPath": planned.OutputPath, "reason": statErr.Error()},
		)))
	}

	outcome, splitErr := splitFileToDirectory(ctx, planned.InputPath, planned.OutputPath, partSizeBytes, inputInfo)
	if splitErr != nil {
		return fail(splitJobError(splitErr))
	}

	return models.JobResultItem{
		InputPath:   planned.InputPath,
		OutputPath:  planned.OutputPath,
		Outputs:     []string{planned.OutputPath},
		OutputCount: 1,
		Success:     true,
		Message: fmt.Sprintf(
			"Split %s into %d %s in %s.",
			filepath.Base(planned.InputPath),
			outcome.partCount,
			pluralizePart(outcome.partCount),
			filepath.Base(planned.OutputPath),
		),
		Details: map[string]any{
			"partCount":     outcome.partCount,
			"sizeBytes":     outcome.sizeBytes,
			"sha256":        outcome.sha256,
			"partSizeBytes": partSizeBytes,
			"manifest":      splitManifestName(splitStemFor(planned.InputPath)),
			"verified":      true,
		},
	}
}

// splitFileToDirectory streams the input into a fresh staging folder, writes
// the manifest, verifies the staged bytes by re-reading every part, and only
// then publishes the directory atomically. A failure or cancellation removes
// the staging folder, leaving no partial output behind.
func splitFileToDirectory(ctx context.Context, inputPath, outputPath string, partSizeBytes int64, inputInfo os.FileInfo) (splitOutcome, *SplitError) {
	targetDir := filepath.Dir(outputPath)
	staging, err := os.MkdirTemp(targetDir, ".fileforge-split-*.tmp")
	if err != nil {
		return splitOutcome{}, splitError(
			ErrorCodeSplitWriteFailed,
			fmt.Sprintf("staging folder for %s could not be created", filepath.Base(outputPath)),
			map[string]any{"outputPath": outputPath, "reason": err.Error()},
		)
	}
	defer func() { _ = os.RemoveAll(staging) }()

	source, err := os.Open(inputPath)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return splitOutcome{}, splitError(
				ErrorCodeSplitInputNotFound,
				fmt.Sprintf("%s was not found", filepath.Base(inputPath)),
				map[string]any{"inputPath": inputPath},
			)
		}

		return splitOutcome{}, splitError(
			ErrorCodeSplitInputError,
			fmt.Sprintf("%s could not be read", filepath.Base(inputPath)),
			map[string]any{"inputPath": inputPath, "reason": err.Error()},
		)
	}
	defer func() { _ = source.Close() }()

	sizeBytes := inputInfo.Size()
	partCount := splitPartCount(sizeBytes, partSizeBytes)
	width := splitPartWidth(partCount)
	stem := splitStemFor(inputPath)
	partMode := stageFilePermissions(inputInfo)
	hasher := sha256.New()
	buffer := make([]byte, splitCopyBufferBytes)
	parts := make([]SplitManifestPart, 0, partCount)

	for index := 1; index <= partCount; index++ {
		if ctxErr := ctx.Err(); ctxErr != nil {
			return splitOutcome{}, splitError(ErrorCodeSplitCancelled, ctxErr.Error(), map[string]any{"inputPath": inputPath})
		}

		expectedSize := partSizeBytes
		if index == partCount {
			expectedSize = sizeBytes - int64(partCount-1)*partSizeBytes
			if expectedSize < 0 {
				expectedSize = 0
			}
		}

		partName := splitPartName(stem, index, width)
		partPath := filepath.Join(staging, partName)
		partFile, createErr := os.OpenFile(partPath, os.O_CREATE|os.O_EXCL|os.O_WRONLY, partMode)
		if createErr != nil {
			return splitOutcome{}, splitError(
				ErrorCodeSplitWriteFailed,
				fmt.Sprintf("%s could not be written", partName),
				map[string]any{"outputPath": outputPath, "part": partName, "reason": createErr.Error()},
			)
		}

		written, copyErr := splitCopyPart(ctx, partFile, source, hasher, buffer, expectedSize)
		if copyErr != nil {
			_ = partFile.Close()
			if errors.Is(copyErr, context.Canceled) || errors.Is(copyErr, context.DeadlineExceeded) {
				return splitOutcome{}, splitError(ErrorCodeSplitCancelled, copyErr.Error(), map[string]any{"inputPath": inputPath})
			}
			if errors.Is(copyErr, errSplitSourceChanged) {
				return splitOutcome{}, splitError(
					ErrorCodeSplitSourceChanged,
					fmt.Sprintf("%s changed while it was being split", filepath.Base(inputPath)),
					map[string]any{"inputPath": inputPath, "part": partName},
				)
			}
			return splitOutcome{}, splitError(
				ErrorCodeSplitInputError,
				fmt.Sprintf("%s changed while it was being split", filepath.Base(inputPath)),
				map[string]any{"inputPath": inputPath, "reason": copyErr.Error()},
			)
		}
		if written != expectedSize {
			_ = partFile.Close()
			return splitOutcome{}, splitError(
				ErrorCodeSplitSourceChanged,
				fmt.Sprintf("%s changed while it was being split", filepath.Base(inputPath)),
				map[string]any{"inputPath": inputPath, "part": partName, "expectedBytes": expectedSize, "writtenBytes": written},
			)
		}
		if syncErr := partFile.Sync(); syncErr != nil {
			_ = partFile.Close()
			return splitOutcome{}, splitError(
				ErrorCodeSplitWriteFailed,
				fmt.Sprintf("%s could not be written", partName),
				map[string]any{"outputPath": outputPath, "part": partName, "reason": syncErr.Error()},
			)
		}
		if closeErr := partFile.Close(); closeErr != nil {
			return splitOutcome{}, splitError(
				ErrorCodeSplitWriteFailed,
				fmt.Sprintf("%s could not be written", partName),
				map[string]any{"outputPath": outputPath, "part": partName, "reason": closeErr.Error()},
			)
		}

		parts = append(parts, SplitManifestPart{Name: partName, SizeBytes: written})
	}

	// The source must end exactly where it said it would; a grown file is a
	// source change, not a silent truncation.
	extra := make([]byte, 1)
	if read, readErr := source.Read(extra); read > 0 {
		return splitOutcome{}, splitError(
			ErrorCodeSplitSourceChanged,
			fmt.Sprintf("%s grew while it was being split", filepath.Base(inputPath)),
			map[string]any{"inputPath": inputPath},
		)
	} else if readErr != nil && !errors.Is(readErr, io.EOF) {
		return splitOutcome{}, splitError(
			ErrorCodeSplitInputError,
			fmt.Sprintf("%s could not be read", filepath.Base(inputPath)),
			map[string]any{"inputPath": inputPath, "reason": readErr.Error()},
		)
	}

	digest := hex.EncodeToString(hasher.Sum(nil))
	manifest := SplitManifest{
		Format:        splitManifestFormat,
		Version:       splitManifestVersion,
		OriginalName:  filepath.Base(inputPath),
		SizeBytes:     sizeBytes,
		SHA256:        digest,
		PartSizeBytes: partSizeBytes,
		PartCount:     partCount,
		Parts:         parts,
	}
	manifestName := splitManifestName(stem)
	if manifestErr := writeSplitManifest(filepath.Join(staging, manifestName), manifest); manifestErr != nil {
		return splitOutcome{}, splitError(
			ErrorCodeSplitWriteFailed,
			fmt.Sprintf("%s could not be written", manifestName),
			map[string]any{"outputPath": outputPath, "reason": manifestErr.Error()},
		)
	}

	if verifyErr := verifySplitDirectory(ctx, staging, manifest); verifyErr != nil {
		return splitOutcome{}, verifyErr
	}
	if chmodErr := os.Chmod(staging, 0o755); chmodErr != nil {
		return splitOutcome{}, splitError(
			ErrorCodeSplitWriteFailed,
			fmt.Sprintf("%s could not be published", filepath.Base(outputPath)),
			map[string]any{"outputPath": outputPath, "reason": chmodErr.Error()},
		)
	}

	if freeErr := ensureTargetFree(outputPath); freeErr != nil {
		if errors.Is(freeErr, os.ErrExist) {
			return splitOutcome{}, splitError(
				ErrorCodeSplitOutputExists,
				fmt.Sprintf("%s already exists; nothing was overwritten", filepath.Base(outputPath)),
				map[string]any{"outputPath": outputPath},
			)
		}
		return splitOutcome{}, splitError(
			ErrorCodeSplitWriteFailed,
			fmt.Sprintf("%s could not be published", filepath.Base(outputPath)),
			map[string]any{"outputPath": outputPath, "reason": freeErr.Error()},
		)
	}
	if renameErr := os.Rename(staging, outputPath); renameErr != nil {
		if errors.Is(renameErr, os.ErrExist) {
			return splitOutcome{}, splitError(
				ErrorCodeSplitOutputExists,
				fmt.Sprintf("%s already exists; nothing was overwritten", filepath.Base(outputPath)),
				map[string]any{"outputPath": outputPath},
			)
		}
		return splitOutcome{}, splitError(
			ErrorCodeSplitWriteFailed,
			fmt.Sprintf("%s could not be published", filepath.Base(outputPath)),
			map[string]any{"outputPath": outputPath, "reason": renameErr.Error()},
		)
	}

	if verifyErr := verifyPublishedSplit(outputPath, manifest); verifyErr != nil {
		_ = os.RemoveAll(outputPath)
		return splitOutcome{}, verifyErr
	}

	return splitOutcome{partCount: partCount, sizeBytes: sizeBytes, sha256: digest}, nil
}

var errSplitSourceChanged = errors.New("split source changed")

// splitCopyPart copies at most expectedSize bytes from source into one part,
// hashing every chunk as part of the source SHA-256.
func splitCopyPart(ctx context.Context, dst io.Writer, src io.Reader, hasher io.Writer, buffer []byte, expectedSize int64) (int64, error) {
	var written int64
	for written < expectedSize {
		if ctxErr := ctx.Err(); ctxErr != nil {
			return written, ctxErr
		}
		remaining := expectedSize - written
		toRead := int64(len(buffer))
		if remaining < toRead {
			toRead = remaining
		}
		read, readErr := src.Read(buffer[:toRead])
		if read > 0 {
			if _, writeErr := dst.Write(buffer[:read]); writeErr != nil {
				return written, writeErr
			}
			_, _ = hasher.Write(buffer[:read])
			written += int64(read)
		}
		if readErr != nil {
			if errors.Is(readErr, io.EOF) {
				return written, nil
			}
			return written, readErr
		}
	}
	if written < expectedSize {
		return written, errSplitSourceChanged
	}

	return written, nil
}

func writeSplitManifest(path string, manifest SplitManifest) error {
	payload, err := json.MarshalIndent(manifest, "", "  ")
	if err != nil {
		return err
	}
	payload = append(payload, '\n')

	file, err := os.OpenFile(path, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o644)
	if err != nil {
		return err
	}
	if _, writeErr := file.Write(payload); writeErr != nil {
		_ = file.Close()

		return writeErr
	}
	if syncErr := file.Sync(); syncErr != nil {
		_ = file.Close()

		return syncErr
	}

	return file.Close()
}

// parseSplitManifest strictly decodes a manifest: unknown fields, trailing JSON
// values and contradictory numbers are refused.
func parseSplitManifest(data []byte) (SplitManifest, error) {
	var manifest SplitManifest
	decoder := json.NewDecoder(strings.NewReader(string(data)))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&manifest); err != nil {
		return SplitManifest{}, err
	}
	var trailing any
	if err := decoder.Decode(&trailing); !errors.Is(err, io.EOF) {
		if err == nil {
			return SplitManifest{}, errors.New("manifest has trailing JSON")
		}

		return SplitManifest{}, err
	}
	manifest.SHA256 = strings.ToLower(strings.TrimSpace(manifest.SHA256))
	if err := validateSplitManifest(manifest); err != nil {
		return SplitManifest{}, err
	}

	return manifest, nil
}

func validateSplitManifest(manifest SplitManifest) error {
	if manifest.Format != splitManifestFormat {
		return fmt.Errorf("unsupported manifest format %q", manifest.Format)
	}
	if manifest.Version != splitManifestVersion {
		return fmt.Errorf("unsupported manifest version %d", manifest.Version)
	}
	if strings.TrimSpace(manifest.OriginalName) == "" {
		return errors.New("manifest has no original file name")
	}
	if manifest.SizeBytes < 0 {
		return errors.New("manifest sizeBytes cannot be negative")
	}
	if !fsx.IsDigestHex(fsx.DigestAlgorithmSHA256, manifest.SHA256) {
		return errors.New("manifest sha256 is not a valid SHA-256 digest")
	}
	if manifest.PartSizeBytes < splitMinPartSizeBytes || manifest.PartSizeBytes > splitMaxPartSizeBytes {
		return errors.New("manifest partSizeBytes is out of range")
	}
	if manifest.PartCount < 1 || manifest.PartCount > splitMaxParts {
		return errors.New("manifest partCount is out of range")
	}
	if len(manifest.Parts) != manifest.PartCount {
		return errors.New("manifest part count does not match its parts list")
	}

	var total int64
	for index, part := range manifest.Parts {
		if part.Name == "" || filepath.Base(part.Name) != part.Name || strings.ContainsAny(part.Name, `/\`) {
			return fmt.Errorf("manifest part %d has an invalid name", index+1)
		}
		if part.SizeBytes < 0 {
			return fmt.Errorf("manifest part %d has a negative size", index+1)
		}
		if manifest.SizeBytes > 0 && part.SizeBytes == 0 {
			return fmt.Errorf("manifest part %d is empty for a non-empty file", index+1)
		}
		total += part.SizeBytes
		if index < len(manifest.Parts)-1 {
			if part.SizeBytes != manifest.PartSizeBytes {
				return fmt.Errorf("manifest part %d size does not match partSizeBytes", index+1)
			}
		} else if part.SizeBytes > manifest.PartSizeBytes {
			return fmt.Errorf("manifest last part exceeds partSizeBytes")
		}
	}
	if total != manifest.SizeBytes {
		return errors.New("manifest total size does not match its parts")
	}
	if manifest.SizeBytes == 0 && (manifest.PartCount != 1 || manifest.Parts[0].SizeBytes != 0) {
		return errors.New("empty manifest must have exactly one empty part")
	}
	if manifest.SizeBytes > 0 && manifest.PartCount > 1 && manifest.Parts[0].SizeBytes == 0 {
		return errors.New("manifest non-empty file has an empty part")
	}

	return nil
}

func verifySplitDirectory(ctx context.Context, dir string, want SplitManifest) *SplitError {
	stem := ""
	for _, part := range want.Parts {
		if candidate, _, ok := parseSplitPartFileName(part.Name); ok {
			stem = candidate
			break
		}
	}
	manifestPath := filepath.Join(dir, splitManifestName(stem))
	data, readErr := os.ReadFile(manifestPath)
	if readErr != nil {
		return splitError(
			ErrorCodeSplitVerifyFailed,
			"the split manifest could not be verified",
			map[string]any{"outputPath": dir, "reason": readErr.Error()},
		)
	}
	written, parseErr := parseSplitManifest(data)
	if parseErr != nil {
		return splitError(
			ErrorCodeSplitVerifyFailed,
			"the split manifest could not be verified",
			map[string]any{"outputPath": dir, "reason": parseErr.Error()},
		)
	}
	if !reflect.DeepEqual(written, want) {
		return splitError(
			ErrorCodeSplitVerifyFailed,
			"the split manifest does not match what was written",
			map[string]any{"outputPath": dir},
		)
	}

	entries, entryErr := os.ReadDir(dir)
	if entryErr != nil {
		return splitError(
			ErrorCodeSplitVerifyFailed,
			"the split output could not be verified",
			map[string]any{"outputPath": dir, "reason": entryErr.Error()},
		)
	}
	if len(entries) != len(want.Parts)+1 {
		return splitError(
			ErrorCodeSplitVerifyFailed,
			"the split output has an unexpected file count",
			map[string]any{"outputPath": dir, "expectedFiles": len(want.Parts) + 1, "actualFiles": len(entries)},
		)
	}

	hasher := sha256.New()
	buffer := make([]byte, splitCopyBufferBytes)
	var total int64
	for _, part := range want.Parts {
		info, statErr := os.Lstat(filepath.Join(dir, part.Name))
		if statErr != nil || info.Mode()&os.ModeSymlink != 0 || !info.Mode().IsRegular() {
			return splitError(
				ErrorCodeSplitVerifyFailed,
				fmt.Sprintf("%s could not be verified after writing", part.Name),
				map[string]any{"outputPath": dir, "part": part.Name},
			)
		}
		if info.Size() != part.SizeBytes {
			return splitError(
				ErrorCodeSplitVerifyFailed,
				fmt.Sprintf("%s has %d bytes, expected %d", part.Name, info.Size(), part.SizeBytes),
				map[string]any{"outputPath": dir, "part": part.Name, "expectedBytes": part.SizeBytes, "actualBytes": info.Size()},
			)
		}
		if hashErr := hashFileInto(ctx, filepath.Join(dir, part.Name), hasher, buffer); hashErr != nil {
			if ctx != nil && ctx.Err() != nil {
				return splitError(ErrorCodeSplitCancelled, ctx.Err().Error(), map[string]any{"outputPath": dir})
			}
			return splitError(
				ErrorCodeSplitVerifyFailed,
				fmt.Sprintf("%s could not be verified after writing", part.Name),
				map[string]any{"outputPath": dir, "part": part.Name, "reason": hashErr.Error()},
			)
		}
		total += info.Size()
	}
	if total != want.SizeBytes {
		return splitError(
			ErrorCodeSplitVerifyFailed,
			fmt.Sprintf("the split output has %d bytes, expected %d", total, want.SizeBytes),
			map[string]any{"outputPath": dir, "expectedBytes": want.SizeBytes, "actualBytes": total},
		)
	}
	if !strings.EqualFold(hex.EncodeToString(hasher.Sum(nil)), want.SHA256) {
		return splitError(
			ErrorCodeSplitVerifyFailed,
			"the written parts do not reproduce the source SHA-256",
			map[string]any{"outputPath": dir, "expectedSha256": want.SHA256},
		)
	}

	return nil
}

func verifyPublishedSplit(outputPath string, manifest SplitManifest) *SplitError {
	info, err := os.Lstat(outputPath)
	if err != nil || info.Mode()&os.ModeSymlink != 0 || !info.IsDir() {
		return splitError(
			ErrorCodeSplitVerifyFailed,
			fmt.Sprintf("%s is missing after publishing", filepath.Base(outputPath)),
			map[string]any{"outputPath": outputPath},
		)
	}
	for _, part := range manifest.Parts {
		partInfo, statErr := os.Lstat(filepath.Join(outputPath, part.Name))
		if statErr != nil || partInfo.Mode()&os.ModeSymlink != 0 || !partInfo.Mode().IsRegular() || partInfo.Size() != part.SizeBytes {
			return splitError(
				ErrorCodeSplitVerifyFailed,
				fmt.Sprintf("%s is missing or wrong after publishing", part.Name),
				map[string]any{"outputPath": outputPath, "part": part.Name},
			)
		}
	}

	return nil
}

func hashFileInto(ctx context.Context, path string, hasher io.Writer, buffer []byte) error {
	file, err := os.Open(path)
	if err != nil {
		return err
	}
	defer func() { _ = file.Close() }()

	for {
		if ctx != nil {
			if ctxErr := ctx.Err(); ctxErr != nil {
				return ctxErr
			}
		}
		read, readErr := file.Read(buffer)
		if read > 0 {
			_, _ = hasher.Write(buffer[:read])
		}
		if errors.Is(readErr, io.EOF) {
			return nil
		}
		if readErr != nil {
			return readErr
		}
	}
}

func firstSplitItemError(items []models.JobResultItem) *models.JobError {
	for _, item := range items {
		if !item.Success && item.Error != nil {
			return item.Error
		}
	}

	return nil
}
