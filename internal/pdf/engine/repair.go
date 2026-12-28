package engine

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"

	"fileforge-desktop/internal/platform/execx"
	"fileforge-desktop/internal/toolchain"

	"github.com/IvanDec0/go-pdfgen/pdfedit"
)

// PDF repair. Clean files are copied unchanged; damaged files are recovered
// with go-pdfgen's bounded WithRepair parser; if that fails, an optional
// Ghostscript pdfwrite rewrite is the last resort. Every path stages the
// output, reopens it to prove it has pages, and publishes it atomically without
// touching the input.

const (
	ErrorCodeRepairFailed             = "PDF_REPAIR_FAILED"
	ErrorCodeRepairUnrepairable       = "PDF_REPAIR_UNREPAIRABLE"
	ErrorCodeRepairEncrypted          = "PDF_REPAIR_ENCRYPTED"
	ErrorCodeRepairNoPages            = "PDF_REPAIR_NO_PAGES"
	ErrorCodeRepairGhostscriptMissing = "PDF_REPAIR_GHOSTSCRIPT_MISSING"
	ErrorCodeRepairVerifyFailed       = "PDF_REPAIR_VERIFY_FAILED"
	ErrorCodeRepairExecutionMissing   = "PDF_REPAIR_EXECUTION_MISSING_RESULT"

	RepairStrategyCopy        = "copy"
	RepairStrategyNative      = "native"
	RepairStrategyGhostscript = "ghostscript"

	repairGhostscriptTimeout = 3 * time.Minute
)

// RepairOutcome reports how a damaged PDF was recovered. Report is the library
// recovery summary for the native path; the Ghostscript fallback leaves it
// zero and records LibraryError instead.
type RepairOutcome struct {
	Strategy     string
	Repaired     bool
	PageCount    int
	SizeBytes    int64
	Report       pdfedit.RepairReport
	Warnings     []string
	FallbackUsed bool
	LibraryError string
}

// RepairGhostscriptRunner runs the pdfwrite rewrite fallback. It is a
// package-level variable so tests can inject a deterministic stub.
var RepairGhostscriptRunner = func(ctx context.Context, inputPath, outputPath string) *PageOpError {
	return runRepairGhostscript(ctx, inputPath, outputPath)
}

func RepairGhostscriptMissingError(cause error) *PageOpError {
	candidates := strings.Join(toolchain.GhostscriptBinaryNames, ", ")
	details := map[string]any{"runtime": "gs", "candidates": candidates}
	if cause != nil {
		details["libraryError"] = cause.Error()
	}
	return &PageOpError{
		Code:    ErrorCodeRepairGhostscriptMissing,
		Message: fmt.Sprintf("the built-in PDF repair could not recover this file and Ghostscript (%s) is required for the rewrite fallback but is not installed. Install Ghostscript and try again.", candidates),
		Cause:   cause,
		Details: details,
	}
}

// RepairPDF recovers inputPath into a new outputPath. The input is never
// modified and an existing output is never overwritten.
func RepairPDF(ctx context.Context, inputPath, outputPath string) (RepairOutcome, *PageOpError) {
	outcome := RepairOutcome{}
	if err := ctx.Err(); err != nil {
		return outcome, pageOpCanceled("repair canceled", err)
	}
	if inputErr := ValidatePageOpInput(inputPath); inputErr != nil {
		return outcome, inputErr
	}
	if outputErr := validatePageOpFileOutput(inputPath, outputPath); outputErr != nil {
		return outcome, outputErr
	}

	doc, openErr := pdfedit.OpenFile(inputPath)
	if openErr == nil && doc.PageCount() > 0 {
		return repairByCopy(ctx, inputPath, outputPath, doc.PageCount())
	}

	repaired, repairErr := pdfedit.OpenFile(inputPath, pdfedit.WithRepair(true))
	if repairErr != nil {
		return repairWithFallback(ctx, inputPath, outputPath, repairErr)
	}
	pageCount := repaired.PageCount()
	if pageCount < 1 {
		return outcome, &PageOpError{
			Code:    ErrorCodeRepairNoPages,
			Message: fmt.Sprintf("the PDF has no recoverable pages: %s", filepath.Base(inputPath)),
		}
	}

	report := repaired.RepairReport()
	stagedPath, stageErr := createRepairTemp(outputPath)
	if stageErr != nil {
		return outcome, stageErr
	}
	defer func() { _ = os.Remove(stagedPath) }()

	if saveErr := repaired.Save(stagedPath, pdfedit.SaveOptions{}); saveErr != nil {
		return outcome, &PageOpError{
			Code:    ErrorCodeRepairFailed,
			Message: fmt.Sprintf("failed to save the repaired PDF: %s", filepath.Base(inputPath)),
			Cause:   saveErr,
		}
	}

	size, verifiedPages, publishErr := verifyAndPublishRepairOutput(ctx, stagedPath, outputPath, inputPath, pageCount)
	if publishErr != nil {
		return outcome, publishErr
	}

	outcome = RepairOutcome{
		Strategy:  RepairStrategyNative,
		Repaired:  true,
		PageCount: verifiedPages,
		SizeBytes: size,
		Report:    report,
		Warnings:  repairReportWarnings(report),
	}
	return outcome, nil
}

func repairByCopy(ctx context.Context, inputPath, outputPath string, pageCount int) (RepairOutcome, *PageOpError) {
	outcome := RepairOutcome{Strategy: RepairStrategyCopy, Repaired: false, PageCount: pageCount}
	stagedPath, stageErr := createRepairTemp(outputPath)
	if stageErr != nil {
		return outcome, stageErr
	}
	defer func() { _ = os.Remove(stagedPath) }()

	if copyErr := copyFileContents(inputPath, stagedPath); copyErr != nil {
		return outcome, &PageOpError{
			Code:    ErrorCodeRepairFailed,
			Message: fmt.Sprintf("failed to copy the readable PDF: %s", filepath.Base(inputPath)),
			Cause:   copyErr,
		}
	}
	size, verifiedPages, publishErr := verifyAndPublishRepairOutput(ctx, stagedPath, outputPath, inputPath, pageCount)
	if publishErr != nil {
		return outcome, publishErr
	}
	outcome.PageCount = verifiedPages
	outcome.SizeBytes = size
	return outcome, nil
}

func repairWithFallback(ctx context.Context, inputPath, outputPath string, repairErr error) (RepairOutcome, *PageOpError) {
	outcome := RepairOutcome{}
	if errors.Is(repairErr, pdfedit.ErrRepairNoPages) {
		return outcome, &PageOpError{
			Code:    ErrorCodeRepairNoPages,
			Message: fmt.Sprintf("the PDF has no recoverable pages: %s", filepath.Base(inputPath)),
			Cause:   repairErr,
		}
	}
	if errors.Is(repairErr, pdfedit.ErrRepairEncrypted) ||
		errors.Is(repairErr, pdfedit.ErrEncrypted) ||
		errors.Is(repairErr, pdfedit.ErrWrongPassword) {
		return outcome, &PageOpError{
			Code:    ErrorCodeRepairEncrypted,
			Message: fmt.Sprintf("%s is encrypted and cannot be repaired; decrypt it with PDF Protect first", filepath.Base(inputPath)),
			Cause:   repairErr,
		}
	}

	stagedPath, stageErr := createRepairTemp(outputPath)
	if stageErr != nil {
		return outcome, stageErr
	}
	defer func() { _ = os.Remove(stagedPath) }()

	fallbackErr := RepairGhostscriptRunner(ctx, inputPath, stagedPath)
	if fallbackErr != nil {
		if ctxErr := ctx.Err(); ctxErr != nil {
			return outcome, pageOpCanceled("repair canceled", ctxErr)
		}
		if fallbackErr.Code == pageOpCanceledCode {
			return outcome, fallbackErr
		}
		if fallbackErr.Code == ErrorCodeRepairGhostscriptMissing {
			return outcome, RepairGhostscriptMissingError(repairErr)
		}
		return outcome, &PageOpError{
			Code:    ErrorCodeRepairUnrepairable,
			Message: fmt.Sprintf("the PDF could not be repaired by the built-in engine or Ghostscript: %s", filepath.Base(inputPath)),
			Cause:   repairErr,
			Details: map[string]any{
				"libraryError":    repairErr.Error(),
				"fallbackCode":    fallbackErr.Code,
				"fallbackMessage": fallbackErr.Message,
			},
		}
	}

	size, verifiedPages, publishErr := verifyAndPublishRepairOutput(ctx, stagedPath, outputPath, inputPath, 0)
	if publishErr != nil {
		return outcome, publishErr
	}
	outcome = RepairOutcome{
		Strategy:     RepairStrategyGhostscript,
		Repaired:     true,
		PageCount:    verifiedPages,
		SizeBytes:    size,
		FallbackUsed: true,
		LibraryError: repairErr.Error(),
		Warnings:     []string{"Recovered with Ghostscript pdfwrite rewrite after the built-in repair failed."},
	}
	return outcome, nil
}

// runRepairGhostscript performs the pdfwrite rewrite fallback. Command-line
// input and output are the only file access; -dSAFER stays enabled.
func runRepairGhostscript(ctx context.Context, inputPath, outputPath string) *PageOpError {
	if err := ctx.Err(); err != nil {
		return pageOpCanceled("repair canceled", err)
	}
	binaryPath, found := ResolveGhostscriptPath()
	if !found {
		return RepairGhostscriptMissingError(nil)
	}
	result, runErr := execx.Run(ctx, execx.Command{
		Path: binaryPath,
		Args: []string{
			"-q",
			"-dBATCH",
			"-dNOPAUSE",
			"-dSAFER",
			"-sDEVICE=pdfwrite",
			"-dCompatibilityLevel=1.7",
			"-sOutputFile=" + outputPath,
			inputPath,
		},
		Timeout: repairGhostscriptTimeout,
	})
	if runErr != nil {
		if ctxErr := ctx.Err(); ctxErr != nil {
			return pageOpCanceled("repair canceled", ctxErr)
		}
		if errors.Is(runErr, exec.ErrNotFound) {
			return RepairGhostscriptMissingError(runErr)
		}
		details := map[string]any{"runtime": filepath.Base(binaryPath)}
		if trimmed := strings.TrimSpace(result.Stderr); trimmed != "" {
			details["stderr"] = trimmed
		}
		return &PageOpError{
			Code:    ErrorCodeRepairFailed,
			Message: "Ghostscript pdfwrite rewrite fallback failed",
			Cause:   runErr,
			Details: details,
		}
	}
	info, statErr := os.Stat(outputPath)
	if statErr != nil || info.Size() == 0 {
		if statErr == nil {
			statErr = errors.New("ghostscript produced an empty file")
		}
		return &PageOpError{
			Code:    ErrorCodeRepairFailed,
			Message: "Ghostscript did not produce a rewritten PDF",
			Cause:   statErr,
		}
	}
	return nil
}

func createRepairTemp(outputPath string) (string, *PageOpError) {
	dir := filepath.Dir(outputPath)
	file, err := os.CreateTemp(dir, ".fileforge-repair-*.pdf")
	if err != nil {
		return "", &PageOpError{
			Code:    ErrorCodeOutputDirNotWritable,
			Message: fmt.Sprintf("output directory is not writable: %s", dir),
			Cause:   err,
		}
	}
	path := file.Name()
	if closeErr := file.Close(); closeErr != nil {
		_ = os.Remove(path)
		return "", &PageOpError{
			Code:    ErrorCodeOutputDirNotWritable,
			Message: fmt.Sprintf("output directory is not writable: %s", dir),
			Cause:   closeErr,
		}
	}
	return path, nil
}

func verifyAndPublishRepairOutput(ctx context.Context, stagedPath, outputPath, inputPath string, expectedPages int) (int64, int, *PageOpError) {
	if err := ctx.Err(); err != nil {
		return 0, 0, pageOpCanceled("repair canceled", err)
	}
	doc, openErr := pdfedit.OpenFile(stagedPath)
	if openErr != nil {
		return 0, 0, &PageOpError{
			Code:    ErrorCodeRepairVerifyFailed,
			Message: fmt.Sprintf("the repaired output could not be read back: %s", filepath.Base(outputPath)),
			Cause:   openErr,
		}
	}
	pages := doc.PageCount()
	if pages < 1 {
		return 0, 0, &PageOpError{
			Code:    ErrorCodeRepairVerifyFailed,
			Message: fmt.Sprintf("the repaired output has no pages: %s", filepath.Base(outputPath)),
		}
	}
	if expectedPages > 0 && pages != expectedPages {
		return 0, 0, &PageOpError{
			Code:    ErrorCodeRepairVerifyFailed,
			Message: fmt.Sprintf("the repaired output has %d page(s); expected %d", pages, expectedPages),
			Details: map[string]any{"expected": expectedPages, "actual": pages},
		}
	}

	if chmodErr := os.Chmod(stagedPath, outputFilePermissions(inputPath)); chmodErr != nil {
		return 0, 0, &PageOpError{
			Code:    ErrorCodeRepairFailed,
			Message: "failed to prepare the repaired output",
			Cause:   chmodErr,
		}
	}
	if _, statErr := os.Stat(outputPath); statErr == nil {
		return 0, 0, &PageOpError{
			Code:    ErrorCodeOutputAlreadyExists,
			Message: fmt.Sprintf("output already exists: %s", outputPath),
		}
	} else if !errors.Is(statErr, os.ErrNotExist) {
		return 0, 0, &PageOpError{
			Code:    ErrorCodeOutputDirNotWritable,
			Message: fmt.Sprintf("output path is not accessible: %s", outputPath),
			Cause:   statErr,
		}
	}
	if renameErr := os.Rename(stagedPath, outputPath); renameErr != nil {
		return 0, 0, &PageOpError{
			Code:    ErrorCodeRepairFailed,
			Message: "failed to write the repaired PDF",
			Cause:   renameErr,
		}
	}
	info, statErr := os.Stat(outputPath)
	if statErr != nil {
		return 0, 0, &PageOpError{
			Code:    ErrorCodeRepairFailed,
			Message: "failed to inspect the repaired PDF",
			Cause:   statErr,
		}
	}
	return info.Size(), pages, nil
}

func repairReportWarnings(report pdfedit.RepairReport) []string {
	warnings := make([]string, 0, len(report.Warnings))
	for _, warning := range report.Warnings {
		message := strings.TrimSpace(warning.Message)
		if message == "" {
			warnings = append(warnings, string(warning.Code))
			continue
		}
		warnings = append(warnings, fmt.Sprintf("%s: %s", warning.Code, message))
	}
	return warnings
}
