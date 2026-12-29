package files

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"strings"

	"fileforge-desktop/internal/models"
	"fileforge-desktop/internal/platform/fsx"
)

const (
	// ToolIDFilesShred overwrites and removes regular files in place.
	ToolIDFilesShred = "tool.files.shred"

	shredOptionPasses      = "passes"
	shredOptionConfirm     = "confirm"
	shredOptionConfirmPlan = "confirmPlan"
	shredOptionShreds      = "shreds"

	shredDefaultPasses = 1
	shredMinPasses     = 1
	shredMaxPasses     = 3

	shredOutputKindFile = "file"

	// ErrorCodeShred* are the stable detail codes of the shred tool.
	ErrorCodeShredInputRequired    = "FILES_SHRED_INPUT_REQUIRED"
	ErrorCodeShredInputNotFound    = "FILES_SHRED_INPUT_NOT_FOUND"
	ErrorCodeShredDuplicateInput   = "FILES_SHRED_DUPLICATE_INPUT"
	ErrorCodeShredSymlinkRefused   = "FILES_SHRED_SYMLINK_REFUSED"
	ErrorCodeShredDirectoryRefused = "FILES_SHRED_DIRECTORY_REFUSED"
	ErrorCodeShredNotRegular       = "FILES_SHRED_NOT_REGULAR"
	ErrorCodeShredOptionInvalid    = "FILES_SHRED_OPTION_INVALID"
	ErrorCodeShredPassesInvalid    = "FILES_SHRED_PASSES_INVALID"
	ErrorCodeShredConfirmRequired  = "FILES_SHRED_CONFIRM_REQUIRED"
	ErrorCodeShredPlanStale        = "FILES_SHRED_PLAN_STALE"
	ErrorCodeShredPlanMismatch     = "FILES_SHRED_PLAN_MISMATCH"
	ErrorCodeShredSourceChanged    = "FILES_SHRED_SOURCE_CHANGED"
	ErrorCodeShredExecution        = "FILES_SHRED_EXECUTION"
	ErrorCodeShredVerifyFailed     = "FILES_SHRED_VERIFY_FAILED"
	ErrorCodeShredCancelled        = "FILES_SHRED_CANCELLED"
)

const shredWarning = "Shredding overwrites each file with random bytes, truncates it and removes it. It cannot be undone. SSDs with TRIM, copy-on-write filesystems, journaled filesystems, RAID, snapshots and backups may retain copies; erasure cannot be guaranteed on those systems."

// ShredError is a typed shred failure with a stable code.
type ShredError struct {
	Code    string
	Message string
	Details map[string]any
	Cause   error
}

func (e *ShredError) Error() string {
	if e == nil {
		return ""
	}
	if e.Cause == nil {
		return e.Message
	}

	return fmt.Sprintf("%s: %v", e.Message, e.Cause)
}

func (e *ShredError) Unwrap() error {
	if e == nil {
		return nil
	}

	return e.Cause
}

func shredError(code, message string, details map[string]any) *ShredError {
	return &ShredError{Code: code, Message: message, Details: details}
}

type shredOptions struct {
	passes      int
	confirm     bool
	confirmPlan string
}

type shredEntry struct {
	Path       string
	Name       string
	SizeBytes  int64
	ModifiedAt int64
	Problem    *ShredError
}

type shredPlan struct {
	Options shredOptions
	Entries []shredEntry
	Hash    string
}

func shredJobError(err *ShredError) *models.JobError {
	if err == nil {
		return nil
	}
	details := make(map[string]any, len(err.Details)+1)
	for key, value := range err.Details {
		details[key] = value
	}
	if err.Cause != nil {
		details["reason"] = err.Cause.Error()
	}

	return models.NewCanonicalJobError(err.Code, err.Message, details)
}

func parseShredRequest(req models.JobRequest) ([]string, shredOptions, *models.JobError) {
	mode := strings.TrimSpace(req.Mode)
	if mode != "single" && mode != "batch" {
		return nil, shredOptions{}, shredJobError(shredError(ErrorCodeShredOptionInvalid, "mode must be single or batch", nil))
	}
	if len(req.InputPaths) == 0 {
		return nil, shredOptions{}, shredJobError(shredError(ErrorCodeShredInputRequired, "Choose at least one file to shred.", nil))
	}
	if mode == "single" && len(req.InputPaths) != 1 {
		return nil, shredOptions{}, shredJobError(shredError(ErrorCodeShredInputRequired, "single mode requires exactly one file", nil))
	}
	if strings.TrimSpace(req.OutputDir) != "" || optionString(req.Options, "outputDir") != "" {
		return nil, shredOptions{}, shredJobError(shredError(
			ErrorCodeShredOptionInvalid,
			"Shred works in place; it cannot write to another folder.",
			nil,
		))
	}

	inputPaths := make([]string, 0, len(req.InputPaths))
	for _, rawPath := range req.InputPaths {
		trimmed := strings.TrimSpace(rawPath)
		if trimmed == "" {
			return nil, shredOptions{}, shredJobError(shredError(ErrorCodeShredInputRequired, "inputPaths contains an empty entry", nil))
		}
		inputPaths = append(inputPaths, trimmed)
	}

	options := shredOptions{
		passes:      shredDefaultPasses,
		confirmPlan: optionString(req.Options, shredOptionConfirmPlan),
	}
	if value, present, err := shredIntOption(req.Options, shredOptionPasses); err != nil {
		return nil, shredOptions{}, err
	} else if present {
		options.passes = value
	}
	if options.passes < shredMinPasses || options.passes > shredMaxPasses {
		return nil, shredOptions{}, shredJobError(shredError(
			ErrorCodeShredPassesInvalid,
			fmt.Sprintf("options.passes must be between %d and %d", shredMinPasses, shredMaxPasses),
			map[string]any{"passes": options.passes},
		))
	}

	confirm, confirmErr := shredBoolOption(req.Options, shredOptionConfirm)
	if confirmErr != nil {
		return nil, shredOptions{}, confirmErr
	}
	options.confirm = confirm

	return inputPaths, options, nil
}

func shredIntOption(raw map[string]any, key string) (int, bool, *models.JobError) {
	if raw == nil {
		return 0, false, nil
	}
	value, exists := raw[key]
	if !exists || value == nil {
		return 0, false, nil
	}
	switch typed := value.(type) {
	case int:
		return typed, true, nil
	case int32:
		return int(typed), true, nil
	case int64:
		return int(typed), true, nil
	case float64:
		if math.IsNaN(typed) || math.IsInf(typed, 0) || typed != math.Trunc(typed) {
			return 0, true, shredJobError(shredError(ErrorCodeShredPassesInvalid, fmt.Sprintf("options.%s must be a whole number", key), nil))
		}
		return int(typed), true, nil
	default:
		return 0, true, shredJobError(shredError(ErrorCodeShredPassesInvalid, fmt.Sprintf("options.%s must be a number", key), nil))
	}
}

func shredBoolOption(raw map[string]any, key string) (bool, *models.JobError) {
	if raw == nil {
		return false, nil
	}
	value, exists := raw[key]
	if !exists || value == nil {
		return false, nil
	}
	flag, ok := value.(bool)
	if !ok {
		return false, shredJobError(shredError(ErrorCodeShredOptionInvalid, fmt.Sprintf("options.%s must be a boolean", key), nil))
	}

	return flag, nil
}

func buildShredPlan(inputPaths []string, options shredOptions) (shredPlan, *ShredError) {
	plan := shredPlan{Options: options, Entries: make([]shredEntry, 0, len(inputPaths))}
	seen := make(map[string]struct{}, len(inputPaths))
	var firstProblem *ShredError

	recordProblem := func(entry *shredEntry, problem *ShredError) {
		if firstProblem == nil {
			firstProblem = problem
		}
		entry.Problem = problem
	}

	for _, inputPath := range inputPaths {
		entry := shredEntry{Path: inputPath, Name: filepath.Base(inputPath)}
		key := fsx.HostPathKey(inputPath)
		if _, duplicate := seen[key]; duplicate {
			recordProblem(&entry, shredError(
				ErrorCodeShredDuplicateInput,
				fmt.Sprintf("%s was added twice", entry.Name),
				map[string]any{"inputPath": inputPath},
			))
			plan.Entries = append(plan.Entries, entry)
			continue
		}
		seen[key] = struct{}{}

		info, err := os.Lstat(inputPath)
		if err != nil {
			if errors.Is(err, os.ErrNotExist) {
				recordProblem(&entry, shredError(
					ErrorCodeShredInputNotFound,
					fmt.Sprintf("%s was not found", entry.Name),
					map[string]any{"inputPath": inputPath},
				))
			} else {
				recordProblem(&entry, shredError(
					ErrorCodeShredInputNotFound,
					fmt.Sprintf("%s cannot be accessed", entry.Name),
					map[string]any{"inputPath": inputPath, "reason": err.Error()},
				))
			}
			plan.Entries = append(plan.Entries, entry)
			continue
		}
		if info.Mode()&os.ModeSymlink != 0 {
			recordProblem(&entry, shredError(
				ErrorCodeShredSymlinkRefused,
				fmt.Sprintf("%s is a symbolic link; shred refuses to follow links", entry.Name),
				map[string]any{"inputPath": inputPath},
			))
			plan.Entries = append(plan.Entries, entry)
			continue
		}
		if info.IsDir() {
			recordProblem(&entry, shredError(
				ErrorCodeShredDirectoryRefused,
				fmt.Sprintf("%s is a directory; shred only accepts regular files", entry.Name),
				map[string]any{"inputPath": inputPath},
			))
			plan.Entries = append(plan.Entries, entry)
			continue
		}
		if !info.Mode().IsRegular() {
			recordProblem(&entry, shredError(
				ErrorCodeShredNotRegular,
				fmt.Sprintf("%s is not a regular file", entry.Name),
				map[string]any{"inputPath": inputPath},
			))
			plan.Entries = append(plan.Entries, entry)
			continue
		}

		entry.SizeBytes = info.Size()
		entry.ModifiedAt = info.ModTime().UnixMilli()
		plan.Entries = append(plan.Entries, entry)
	}

	plan.Hash = shredPlanHash(plan)
	return plan, firstProblem
}

func shredPlanHash(plan shredPlan) string {
	type hashEntry struct {
		Path       string `json:"path"`
		SizeBytes  int64  `json:"sizeBytes"`
		ModifiedAt int64  `json:"modifiedAt"`
	}
	type hashPayload struct {
		Version int         `json:"version"`
		Passes  int         `json:"passes"`
		Entries []hashEntry `json:"entries"`
	}
	payload := hashPayload{
		Version: 1,
		Passes:  plan.Options.passes,
		Entries: make([]hashEntry, 0, len(plan.Entries)),
	}
	for _, entry := range plan.Entries {
		payload.Entries = append(payload.Entries, hashEntry{
			Path:       fsx.HostPathKey(entry.Path),
			SizeBytes:  entry.SizeBytes,
			ModifiedAt: entry.ModifiedAt,
		})
	}
	encoded, err := json.Marshal(payload)
	if err != nil {
		return ""
	}
	sum := sha256.Sum256(encoded)

	return hex.EncodeToString(sum[:])
}

func shredEffectiveOptions(plan shredPlan) map[string]any {
	rows := make([]map[string]any, 0, len(plan.Entries))
	for _, entry := range plan.Entries {
		row := map[string]any{
			"path":       entry.Path,
			"name":       entry.Name,
			"sizeBytes":  entry.SizeBytes,
			"modifiedAt": entry.ModifiedAt,
		}
		if entry.Problem != nil {
			row["problem"] = entry.Problem.Message
			row["problemCode"] = entry.Problem.Code
		}
		rows = append(rows, row)
	}
	options := map[string]any{
		shredOptionPasses:      plan.Options.passes,
		shredOptionConfirmPlan: plan.Hash,
		shredOptionShreds:      rows,
	}

	return options
}

type shredExecutionEntry struct {
	Path       string
	Name       string
	SizeBytes  int64
	ModifiedAt int64
}

func shredEntriesFromEffective(effective map[string]any) map[string]shredExecutionEntry {
	entries := make(map[string]shredExecutionEntry)
	raw, exists := effective[shredOptionShreds]
	if !exists || raw == nil {
		return entries
	}
	var rows []any
	switch typed := raw.(type) {
	case []map[string]any:
		rows = make([]any, 0, len(typed))
		for _, row := range typed {
			rows = append(rows, row)
		}
	case []any:
		rows = typed
	default:
		return entries
	}
	for _, rawRow := range rows {
		row, ok := rawRow.(map[string]any)
		if !ok {
			continue
		}
		path, ok := row["path"].(string)
		if !ok || path == "" {
			continue
		}
		entries[path] = shredExecutionEntry{
			Path:       path,
			Name:       stringField(row, "name"),
			SizeBytes:  int64Field(row, "sizeBytes"),
			ModifiedAt: int64Field(row, "modifiedAt"),
		}
	}

	return entries
}

func shredPassesFromEffective(effective map[string]any) (int, *ShredError) {
	if effective == nil {
		return 0, shredError(ErrorCodeShredPlanMismatch, "the plan has no shred options; plan the job again", nil)
	}
	raw, exists := effective[shredOptionPasses]
	if !exists {
		return 0, shredError(ErrorCodeShredPlanMismatch, "the plan has no pass count; plan the job again", nil)
	}
	passes := 0
	switch typed := raw.(type) {
	case int:
		passes = typed
	case float64:
		passes = int(typed)
	case int64:
		passes = int(typed)
	default:
		return 0, shredError(ErrorCodeShredPlanMismatch, "the plan has an invalid pass count; plan the job again", nil)
	}
	if passes < shredMinPasses || passes > shredMaxPasses {
		return 0, shredError(ErrorCodeShredPassesInvalid, fmt.Sprintf("options.passes must be between %d and %d", shredMinPasses, shredMaxPasses), map[string]any{"passes": passes})
	}

	return passes, nil
}

func shredPrecheck(entry shredExecutionEntry) *ShredError {
	info, err := os.Lstat(entry.Path)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return shredError(ErrorCodeShredInputNotFound, fmt.Sprintf("%s was not found", entry.Name), map[string]any{"inputPath": entry.Path})
		}
		return shredError(ErrorCodeShredExecution, fmt.Sprintf("%s cannot be accessed", entry.Name), map[string]any{"inputPath": entry.Path, "reason": err.Error()})
	}
	if info.Mode()&os.ModeSymlink != 0 {
		return shredError(ErrorCodeShredSymlinkRefused, fmt.Sprintf("%s is a symbolic link; shred refuses to follow links", entry.Name), map[string]any{"inputPath": entry.Path})
	}
	if info.IsDir() {
		return shredError(ErrorCodeShredDirectoryRefused, fmt.Sprintf("%s is a directory; shred only accepts regular files", entry.Name), map[string]any{"inputPath": entry.Path})
	}
	if !info.Mode().IsRegular() {
		return shredError(ErrorCodeShredNotRegular, fmt.Sprintf("%s is not a regular file", entry.Name), map[string]any{"inputPath": entry.Path})
	}
	if info.Size() != entry.SizeBytes || info.ModTime().UnixMilli() != entry.ModifiedAt {
		return shredError(
			ErrorCodeShredSourceChanged,
			fmt.Sprintf("%s changed since the preview; plan the job again", entry.Name),
			map[string]any{"inputPath": entry.Path},
		)
	}

	return nil
}

func shredSuccessItem(entry shredExecutionEntry, bytesOverwritten int64, passes int) models.JobResultItem {
	return models.JobResultItem{
		InputPath: entry.Path,
		Success:   true,
		Message:   fmt.Sprintf("%s shredded", entry.Name),
		Details: map[string]any{
			"path":             entry.Path,
			"name":             entry.Name,
			"sizeBytes":        entry.SizeBytes,
			"bytesOverwritten": bytesOverwritten,
			"passes":           passes,
			"removed":          true,
		},
	}
}

func shredFailureItem(path string, details map[string]any, jobErr *models.JobError) models.JobResultItem {
	merged := make(map[string]any, len(details)+len(jobErr.Details)+2)
	for key, value := range details {
		merged[key] = value
	}
	for key, value := range jobErr.Details {
		if _, exists := merged[key]; !exists {
			merged[key] = value
		}
	}
	item := models.JobResultItem{
		InputPath: path,
		Success:   false,
		Message:   jobErr.Message,
		Error:     jobErr,
	}
	if len(merged) > 0 {
		item.Details = merged
	}

	return item
}

func shredMapShredError(path, name string, written int64, err error) *models.JobError {
	details := map[string]any{"inputPath": path}
	if written > 0 {
		details["bytesOverwritten"] = written
		details["partial"] = true
	}
	switch {
	case errors.Is(err, fsx.ErrShredSymlink):
		return shredJobError(shredError(ErrorCodeShredSymlinkRefused, fmt.Sprintf("%s is a symbolic link; shred refuses to follow links", name), details))
	case errors.Is(err, fsx.ErrShredDirectory):
		return shredJobError(shredError(ErrorCodeShredDirectoryRefused, fmt.Sprintf("%s is a directory; shred only accepts regular files", name), details))
	case errors.Is(err, fsx.ErrShredNotRegular):
		return shredJobError(shredError(ErrorCodeShredNotRegular, fmt.Sprintf("%s is not a regular file", name), details))
	case errors.Is(err, context.Canceled), errors.Is(err, context.DeadlineExceeded):
		details["cancelled"] = true
		return shredJobError(shredError(ErrorCodeShredCancelled, fmt.Sprintf("%s was left partially overwritten because the job was cancelled", name), details))
	default:
		details["reason"] = err.Error()
		return shredJobError(shredError(ErrorCodeShredExecution, fmt.Sprintf("%s could not be shredded", name), details))
	}
}

func firstShredItemError(items []models.JobResultItem) *models.JobError {
	for _, item := range items {
		if !item.Success && item.Error != nil {
			return item.Error
		}
	}

	return nil
}
