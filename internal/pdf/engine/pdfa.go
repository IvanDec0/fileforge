package engine

import (
	"context"
	_ "embed"
	"encoding/hex"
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

// Shared Ghostscript PDF/A conversion. The helper builds the OCRmyPDF-style
// pdfwrite invocation, supplies an sRGB output intent through a generated
// pdfmark definition file (so it stays safe under -dSAFER and does not depend
// on Ghostscript's PDFA_def.ps installation), and validates the result with the
// existing conformance engine.

const (
	PDFAProfile1B = ConformanceProfilePDFA1B
	PDFAProfile2B = ConformanceProfilePDFA2B
	PDFAProfile3B = ConformanceProfilePDFA3B

	PDFADefaultProfile = PDFAProfile2B

	ErrorCodePDFAProfileInvalid      = "PDF_PDFA_PROFILE_INVALID"
	ErrorCodePDFAGhostscriptMissing  = "PDF_PDFA_GHOSTSCRIPT_MISSING"
	ErrorCodePDFAFailed              = "PDF_PDFA_FAILED"
	ErrorCodePDFAVerifyFailed        = "PDF_PDFA_VERIFY_FAILED"
	ErrorCodePDFAExecutionMissingRes = "PDF_PDFA_EXECUTION_MISSING_RESULT"

	// pdfaGhostscriptTimeout bounds one conversion. Ghostscript is a desktop
	// process and a large document can take a while; the job engine can still
	// cancel it through the context.
	pdfaGhostscriptTimeout = 5 * time.Minute
)

//go:embed assets/srgb.icc
var pdfaICCProfile []byte

// PDFAOptions configures one Ghostscript conversion. BinaryPath and Runner
// let callers such as the DOCX→PDF/A path keep their existing dependency
// injection seams; the PDF/A tool uses the production resolver and runner.
type PDFAOptions struct {
	Profile    string
	BinaryPath string
	Runner     func(ctx context.Context, binaryPath string, args []string) (string, error)
}

// PDFAOutcome reports a validated conversion. Report is the conformance report
// that proved the output, either readiness-only or authoritative veraPDF.
type PDFAOutcome struct {
	Profile       string
	Report        ConformanceReport
	Authoritative bool
	Ready         bool
	Warnings      []string
	PageCount     int
	SizeBytes     int64
}

type pdfaProfileSpec struct {
	profile       string
	label         string
	part          int
	compatibility string
}

// PDFAProfiles returns the supported PDF/A conversion profiles in stable order.
func PDFAProfiles() []string {
	return []string{PDFAProfile1B, PDFAProfile2B, PDFAProfile3B}
}

// NormalizePDFAProfile resolves the tool-facing profile id. An empty value
// selects the default PDF/A-2b target; unknown ids are rejected.
func NormalizePDFAProfile(profile string) (string, *PageOpError) {
	trimmed := strings.ToLower(strings.TrimSpace(profile))
	if trimmed == "" {
		trimmed = PDFADefaultProfile
	}
	switch trimmed {
	case PDFAProfile1B, PDFAProfile2B, PDFAProfile3B:
		return trimmed, nil
	default:
		return "", &PageOpError{
			Code:    ErrorCodePDFAProfileInvalid,
			Message: fmt.Sprintf("unknown PDF/A profile %q; use one of %s", strings.TrimSpace(profile), strings.Join(PDFAProfiles(), ", ")),
			Details: map[string]any{"profiles": PDFAProfiles()},
		}
	}
}

func resolvePDFAProfileSpec(profile string) (pdfaProfileSpec, *PageOpError) {
	normalized, err := NormalizePDFAProfile(profile)
	if err != nil {
		return pdfaProfileSpec{}, err
	}
	switch normalized {
	case PDFAProfile1B:
		return pdfaProfileSpec{profile: normalized, label: "PDF/A-1b", part: 1, compatibility: "1.4"}, nil
	case PDFAProfile3B:
		return pdfaProfileSpec{profile: normalized, label: "PDF/A-3b", part: 3, compatibility: "1.7"}, nil
	default:
		return pdfaProfileSpec{profile: normalized, label: "PDF/A-2b", part: 2, compatibility: "1.7"}, nil
	}
}

// PDFAGhostscriptMissingError builds the typed dependency error shared by the
// tool, the engine and the DOCX adapter.
func PDFAGhostscriptMissingError(cause error) *PageOpError {
	candidates := strings.Join(toolchain.GhostscriptBinaryNames, ", ")
	return &PageOpError{
		Code:    ErrorCodePDFAGhostscriptMissing,
		Message: fmt.Sprintf("Ghostscript (%s) is required for PDF/A conversion but is not installed. Install Ghostscript and try again.", candidates),
		Cause:   cause,
		Details: map[string]any{"runtime": "gs", "candidates": candidates},
	}
}

// CheckPDFAGhostscript returns the typed dependency error when Ghostscript is
// not available, without touching the filesystem.
func CheckPDFAGhostscript() *PageOpError {
	if !GhostscriptLookPath() {
		return PDFAGhostscriptMissingError(nil)
	}
	return nil
}

// PDFAGhostscriptRunner runs one PDF/A conversion for ConvertPDFA. It is a
// package-level variable so tests can replace Ghostscript with a deterministic
// stub without installing the binary.
var PDFAGhostscriptRunner = func(ctx context.Context, inputPath, outputPath, profile string) *PageOpError {
	return RunPDFAGhostscript(ctx, inputPath, outputPath, PDFAOptions{Profile: profile})
}

// RunPDFAGhostscript performs the low-level Ghostscript PDF/A conversion into
// outputPath without post-validation. The DOCX→PDF/A path uses it to keep its
// existing runner seam and error mapping; the PDF/A tool uses ConvertPDFA.
func RunPDFAGhostscript(ctx context.Context, inputPath, outputPath string, opts PDFAOptions) *PageOpError {
	if err := ctx.Err(); err != nil {
		return &PageOpError{Code: pageOpCanceledCode, Message: "PDF/A conversion canceled", Cause: err}
	}

	spec, specErr := resolvePDFAProfileSpec(opts.Profile)
	if specErr != nil {
		return specErr
	}
	inputPath = strings.TrimSpace(inputPath)
	outputPath = strings.TrimSpace(outputPath)
	if inputPath == "" {
		return &PageOpError{Code: ErrorCodeValidation, Message: "inputPath is required"}
	}
	if outputPath == "" {
		return &PageOpError{Code: ErrorCodeValidation, Message: "outputPath is required"}
	}

	binaryPath := strings.TrimSpace(opts.BinaryPath)
	if binaryPath == "" {
		resolved, found := ResolveGhostscriptPath()
		if !found {
			return PDFAGhostscriptMissingError(nil)
		}
		binaryPath = resolved
	}

	definitionDir, dirErr := os.MkdirTemp("", "fileforge-pdfa-*")
	if dirErr != nil {
		return &PageOpError{Code: ErrorCodePDFAFailed, Message: "unable to prepare the PDF/A definition file", Cause: dirErr}
	}
	defer func() { _ = os.RemoveAll(definitionDir) }()

	definitionPath, writeErr := writePDFADefinition(definitionDir)
	if writeErr != nil {
		return &PageOpError{Code: ErrorCodePDFAFailed, Message: "unable to prepare the PDF/A definition file", Cause: writeErr}
	}

	args := pdfaGhostscriptArgs(spec, inputPath, outputPath, definitionPath)
	runner := opts.Runner
	if runner == nil {
		runner = runPDFAGhostscriptCommand
	}
	stderr, runErr := runner(ctx, binaryPath, args)
	if runErr != nil {
		if ctxErr := ctx.Err(); ctxErr != nil {
			return &PageOpError{Code: pageOpCanceledCode, Message: "PDF/A conversion canceled", Cause: ctxErr}
		}
		if errors.Is(runErr, exec.ErrNotFound) {
			return PDFAGhostscriptMissingError(runErr)
		}
		details := map[string]any{"runtime": filepath.Base(binaryPath)}
		if trimmed := strings.TrimSpace(stderr); trimmed != "" {
			details["stderr"] = trimmed
		}
		return &PageOpError{
			Code:    ErrorCodePDFAFailed,
			Message: "Ghostscript could not produce the requested PDF/A file",
			Cause:   runErr,
			Details: details,
		}
	}

	info, statErr := os.Stat(outputPath)
	if statErr != nil || info.Size() == 0 {
		if statErr == nil {
			statErr = errors.New("ghostscript produced an empty file")
		}
		details := map[string]any{"runtime": filepath.Base(binaryPath)}
		if trimmed := strings.TrimSpace(stderr); trimmed != "" {
			details["stderr"] = trimmed
		}
		return &PageOpError{
			Code:    ErrorCodePDFAFailed,
			Message: "Ghostscript did not produce a PDF/A file",
			Cause:   statErr,
			Details: details,
		}
	}

	return nil
}

// ConvertPDFA converts inputPath to the requested PDF/A profile, validates the
// staged result against the conformance engine (readiness always, veraPDF
// authoritative when installed), and publishes the output atomically. A
// non-conformant staged result is failed and never published.
func ConvertPDFA(ctx context.Context, inputPath, outputPath, profile string) (PDFAOutcome, *PageOpError) {
	outcome := PDFAOutcome{}

	spec, specErr := resolvePDFAProfileSpec(profile)
	if specErr != nil {
		return outcome, specErr
	}
	if err := ctx.Err(); err != nil {
		return outcome, &PageOpError{Code: pageOpCanceledCode, Message: "PDF/A conversion canceled", Cause: err}
	}
	if inputErr := ValidatePageOpInput(inputPath); inputErr != nil {
		return outcome, inputErr
	}
	if missingErr := CheckPDFAGhostscript(); missingErr != nil {
		return outcome, missingErr
	}
	if outputErr := validatePageOpFileOutput(inputPath, outputPath); outputErr != nil {
		return outcome, outputErr
	}

	outputDir := filepath.Dir(outputPath)
	stagedFile, createErr := os.CreateTemp(outputDir, ".fileforge-pdfa-*.pdf")
	if createErr != nil {
		return outcome, &PageOpError{
			Code:    ErrorCodeOutputDirNotWritable,
			Message: fmt.Sprintf("output directory is not writable: %s", outputDir),
			Cause:   createErr,
		}
	}
	stagedPath := stagedFile.Name()
	if closeErr := stagedFile.Close(); closeErr != nil {
		_ = os.Remove(stagedPath)
		return outcome, &PageOpError{
			Code:    ErrorCodeOutputDirNotWritable,
			Message: fmt.Sprintf("output directory is not writable: %s", outputDir),
			Cause:   closeErr,
		}
	}
	defer func() { _ = os.Remove(stagedPath) }()

	if convertErr := PDFAGhostscriptRunner(ctx, inputPath, stagedPath, spec.profile); convertErr != nil {
		return outcome, convertErr
	}

	if err := ctx.Err(); err != nil {
		return outcome, &PageOpError{Code: pageOpCanceledCode, Message: "PDF/A conversion canceled", Cause: err}
	}

	doc, openErr := pdfedit.OpenFile(stagedPath)
	if openErr != nil {
		return outcome, &PageOpError{
			Code:    ErrorCodePDFAVerifyFailed,
			Message: fmt.Sprintf("the converted output could not be read back as a PDF"),
			Cause:   openErr,
		}
	}
	pageCount := doc.PageCount()
	if pageCount < 1 {
		return outcome, &PageOpError{Code: ErrorCodePDFAVerifyFailed, Message: "the converted output has no pages"}
	}

	report, analyzeErr := AnalyzeConformance(ctx, stagedPath, spec.profile, ConformanceModeReadiness)
	if analyzeErr != nil {
		if ctxErr := ctx.Err(); ctxErr != nil {
			return outcome, &PageOpError{Code: pageOpCanceledCode, Message: "PDF/A conversion canceled", Cause: ctxErr}
		}
		return outcome, &PageOpError{
			Code:    ErrorCodePDFAVerifyFailed,
			Message: fmt.Sprintf("the converted output could not be checked for %s conformance", spec.label),
			Cause:   analyzeErr,
			Details: map[string]any{"causeCode": analyzeErr.Code, "causeMessage": analyzeErr.Message},
		}
	}
	if report.Summary.Fail > 0 {
		return outcome, pdfaVerifyFailure(spec, report)
	}

	authoritative := false
	if _, found := VeraPDFPath(); found {
		authReport, authErr := AnalyzeConformance(ctx, stagedPath, spec.profile, ConformanceModeAuthoritative)
		if authErr != nil {
			if ctxErr := ctx.Err(); ctxErr != nil {
				return outcome, &PageOpError{Code: pageOpCanceledCode, Message: "PDF/A conversion canceled", Cause: ctxErr}
			}
			return outcome, &PageOpError{
				Code:    ErrorCodePDFAVerifyFailed,
				Message: fmt.Sprintf("veraPDF could not validate the converted output against %s", spec.label),
				Cause:   authErr,
				Details: map[string]any{
					"authoritative": true,
					"causeCode":     authErr.Code,
					"causeMessage":  authErr.Message,
					"checks":        report.Checks,
				},
			}
		}
		report = authReport
		authoritative = true
		if !pdfaReportReady(report) {
			return outcome, pdfaVerifyFailure(spec, report)
		}
	}

	report.FileName = filepath.Base(outputPath)
	warnings := pdfaReportWarnings(report)
	if !authoritative {
		warnings = append(warnings, "veraPDF is not installed; the output passed the built-in PDF/A readiness checks only, which are not a certificate.")
	}

	if chmodErr := os.Chmod(stagedPath, outputFilePermissions(inputPath)); chmodErr != nil {
		return outcome, &PageOpError{Code: ErrorCodePDFAFailed, Message: "failed to prepare the PDF/A output", Cause: chmodErr}
	}
	if _, statErr := os.Stat(outputPath); statErr == nil {
		return outcome, &PageOpError{Code: ErrorCodeOutputAlreadyExists, Message: fmt.Sprintf("output already exists: %s", outputPath)}
	} else if !errors.Is(statErr, os.ErrNotExist) {
		return outcome, &PageOpError{Code: ErrorCodeOutputDirNotWritable, Message: fmt.Sprintf("output path is not accessible: %s", outputPath), Cause: statErr}
	}
	if renameErr := os.Rename(stagedPath, outputPath); renameErr != nil {
		return outcome, &PageOpError{Code: ErrorCodePDFAFailed, Message: "failed to write the PDF/A output", Cause: renameErr}
	}
	finalInfo, statErr := os.Stat(outputPath)
	if statErr != nil {
		return outcome, &PageOpError{Code: ErrorCodePDFAFailed, Message: "failed to inspect the PDF/A output", Cause: statErr}
	}

	outcome = PDFAOutcome{
		Profile:       spec.profile,
		Report:        report,
		Authoritative: authoritative,
		Ready:         true,
		Warnings:      warnings,
		PageCount:     pageCount,
		SizeBytes:     finalInfo.Size(),
	}

	return outcome, nil
}

func pdfaReportReady(report ConformanceReport) bool {
	if !report.Authoritative {
		return report.Summary.Fail == 0
	}
	for _, check := range report.Checks {
		if check.ID == "authoritative-validation" {
			return check.Status == ConformanceStatusPass
		}
	}
	return len(report.FailedRules) == 0
}

func pdfaReportWarnings(report ConformanceReport) []string {
	warnings := make([]string, 0)
	for _, check := range report.Checks {
		if check.Status != ConformanceStatusWarn {
			continue
		}
		label := strings.TrimSpace(check.Label)
		if label == "" {
			label = check.ID
		}
		warnings = append(warnings, fmt.Sprintf("%s: %s", label, check.Reason))
	}
	return warnings
}

func pdfaVerifyFailure(spec pdfaProfileSpec, report ConformanceReport) *PageOpError {
	message := fmt.Sprintf("the converted output failed %s conformance checks", spec.label)
	if report.Authoritative {
		message = fmt.Sprintf("veraPDF reported that the converted output is not compliant with %s", spec.label)
	}
	summary := map[string]any{
		"pass":    report.Summary.Pass,
		"fail":    report.Summary.Fail,
		"warn":    report.Summary.Warn,
		"unknown": report.Summary.Unknown,
	}
	return &PageOpError{
		Code:    ErrorCodePDFAVerifyFailed,
		Message: message,
		Details: map[string]any{
			"profile":       spec.profile,
			"mode":          report.Mode,
			"authoritative": report.Authoritative,
			"ready":         false,
			"summary":       summary,
			"checks":        report.Checks,
			"failedRules":   report.FailedRules,
			"warnings":      pdfaReportWarnings(report),
		},
	}
}

func writePDFADefinition(dir string) (string, error) {
	file, err := os.CreateTemp(dir, ".fileforge-pdfa-def-*.ps")
	if err != nil {
		return "", err
	}
	path := file.Name()
	if _, writeErr := file.WriteString(pdfaDefinitionScript()); writeErr != nil {
		_ = file.Close()
		_ = os.Remove(path)
		return "", writeErr
	}
	if closeErr := file.Close(); closeErr != nil {
		_ = os.Remove(path)
		return "", closeErr
	}
	return path, nil
}

// pdfaDefinitionScript builds the pdfmark prefix that embeds the sRGB ICC
// profile and attaches a GTS_PDFA1 output intent to the catalog. The profile is
// embedded as a hex string so Ghostscript does not need file-read permissions
// beyond its command-line inputs.
func pdfaDefinitionScript() string {
	var builder strings.Builder
	builder.WriteString("%!\n")
	builder.WriteString("[/_objdef {icc_PDFA} /type /stream /OBJ pdfmark\n")
	builder.WriteString("[{icc_PDFA} << /N 3 >> /PUT pdfmark\n")
	fmt.Fprintf(&builder, "[{icc_PDFA} <%s> /PUT pdfmark\n", hex.EncodeToString(pdfaICCProfile))
	builder.WriteString("[/_objdef {OutputIntent_PDFA} /type /dict /OBJ pdfmark\n")
	builder.WriteString("[{OutputIntent_PDFA} <<\n")
	builder.WriteString("  /Type /OutputIntent\n")
	builder.WriteString("  /S /GTS_PDFA1\n")
	builder.WriteString("  /DestOutputProfile {icc_PDFA}\n")
	builder.WriteString("  /OutputConditionIdentifier (sRGB)\n")
	builder.WriteString("  /Info (sRGB IEC61966-2.1)\n")
	builder.WriteString(">> /PUT pdfmark\n")
	builder.WriteString("[{Catalog} << /OutputIntents [ {OutputIntent_PDFA} ] >> /PUT pdfmark\n")
	return builder.String()
}

func pdfaGhostscriptArgs(spec pdfaProfileSpec, inputPath, outputPath, definitionPath string) []string {
	return []string{
		"-q",
		"-dBATCH",
		"-dNOPAUSE",
		"-dSAFER",
		"-sDEVICE=pdfwrite",
		"-dCompatibilityLevel=" + spec.compatibility,
		fmt.Sprintf("-dPDFA=%d", spec.part),
		"-dPDFACompatibilityPolicy=1",
		"-sColorConversionStrategy=RGB",
		"-sProcessColorModel=DeviceRGB",
		"-dNONATIVEFONTMAP",
		"-dSubsetFonts=false",
		"-sOutputFile=" + outputPath,
		definitionPath,
		inputPath,
	}
}

func runPDFAGhostscriptCommand(ctx context.Context, binaryPath string, args []string) (string, error) {
	result, err := execx.Run(ctx, execx.Command{
		Path:    binaryPath,
		Args:    args,
		Timeout: pdfaGhostscriptTimeout,
	})
	return result.Stderr, err
}
