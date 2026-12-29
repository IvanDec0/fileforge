package engine

import (
	"context"
	"errors"
	"fmt"
	"math"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"time"

	"fileforge-desktop/internal/platform/execx"

	"github.com/IvanDec0/go-pdfgen/pdfedit"
)

// PDF content redaction. All content-level logic lives in go-pdfgen's
// pdfedit.Redact: FileForge only translates its own options into
// pdfedit.RedactOptions, enforces its input/output contract, requires the
// engine's verification to pass, optionally cross-checks literal terms with
// pdftotext, and publishes the verified bytes atomically without touching the
// input.

const (
	ErrorCodeRedactInvalidOptions   = "PDF_REDACT_INVALID_OPTIONS"
	ErrorCodeRedactInvalidTarget    = "PDF_REDACT_INVALID_TARGET"
	ErrorCodeRedactEncrypted        = "PDF_REDACT_ENCRYPTED"
	ErrorCodeRedactUnsupported      = "PDF_REDACT_UNSUPPORTED"
	ErrorCodeRedactOptionalContent  = "PDF_REDACT_OPTIONAL_CONTENT"
	ErrorCodeRedactLimit            = "PDF_REDACT_LIMIT"
	ErrorCodeRedactNoMatches        = "PDF_REDACT_NO_MATCHES"
	ErrorCodeRedactVerifyFailed     = "PDF_REDACT_VERIFY_FAILED"
	ErrorCodeRedactFailed           = "PDF_REDACT_FAILED"
	ErrorCodeRedactExecutionMissing = "PDF_REDACT_EXECUTION_MISSING_RESULT"

	// RedactMaxInputBytes bounds one in-memory input read for preview and
	// redaction.
	RedactMaxInputBytes int64 = 512 << 20
	// RedactMaxTerms and RedactMaxRegions bound the number of target lines.
	RedactMaxTerms   = 500
	RedactMaxRegions = 500
	// RedactMaxTermRunes bounds one literal term; regexes use the library's
	// 4096-rune limit.
	RedactMaxTermRunes  = 1024
	RedactMaxRegexRunes = 4096
	// RedactMaxPagesFilter bounds an explicit pages selection.
	RedactMaxPagesFilter = 2000
	// RedactMaxTargets mirrors the library's default target cap after pages
	// expansion.
	RedactMaxTargets = 10000
	// RedactMaxOptionTextRunes bounds the raw terms, regions and pages option
	// strings before splitting.
	RedactMaxOptionTextRunes = 64 * 1024
	// RedactMaxRegionCoordinate rejects absurd region coordinates.
	RedactMaxRegionCoordinate = 1e7
	// RedactMaxWarnings bounds warnings kept in an outcome or report.
	RedactMaxWarnings = 50
	// RedactMaxVerificationIssues bounds verification issues kept in an error.
	RedactMaxVerificationIssues = 10
	// RedactPreviewMaxMatches bounds preview matches returned per file; the
	// total count is still reported.
	RedactPreviewMaxMatches = 200

	redactPreviewRegionWarning = "Preview lists glyphs intersecting region targets only; vector graphics, images and shadings are checked during redaction."
	redactTextCheckTimeout     = 30 * time.Second
)

// redactLookPath resolves pdftotext for the optional literal-term cross-check.
// It is a package variable so tests can simulate a machine without poppler.
var redactLookPath = exec.LookPath

// redactRunTextCheck runs pdftotext over the staged file. It is a package
// variable so tests can inject deterministic output and failures.
var redactRunTextCheck = runRedactTextCheck

func runRedactTextCheck(ctx context.Context, binaryPath, stagedPath string) (string, bool, int, error) {
	var builder strings.Builder
	const maxCaptureBytes = 16 << 20
	truncated := false
	result, runErr := execx.Run(ctx, execx.Command{
		Path:    binaryPath,
		Args:    []string{"-q", "-layout", "-enc", "UTF-8", stagedPath, "-"},
		Timeout: redactTextCheckTimeout,
		Stdout: func(line string) {
			if builder.Len()+len(line)+1 > maxCaptureBytes {
				truncated = true
				return
			}
			builder.WriteString(line)
			builder.WriteByte('\n')
		},
	})
	return builder.String(), truncated, result.ExitCode, runErr
}

// RedactOptions is one validated redaction request shared by the tool and the
// preview service. Terms and Regions are newline-separated; empty lines are
// ignored and each line is trimmed.
type RedactOptions struct {
	// Terms holds literal terms, or Go RE2 regexes when UseRegex is true, one
	// per non-empty line.
	Terms string
	// UseRegex treats every non-empty terms line as a Go RE2 regular
	// expression.
	UseRegex bool
	// Regions holds `page,x,y,width,height` lines (1-based page, points,
	// unrotated page user space, origin bottom-left).
	Regions string
	// Pages optionally restricts term/regex targets to a page selection such
	// as "1-3,5". Empty means all pages. Regions keep their own page.
	Pages string
	// StripHiddenLayers maps to pdfedit.OptionalContentStripHidden; false
	// refuses hidden optional content.
	StripHiddenLayers bool
	// RemoveUnsupportedImages removes whole unsupported images intersecting a
	// target instead of failing closed.
	RemoveUnsupportedImages bool
	// RemoveUnsupportedInlineImages removes intersecting inline images instead
	// of failing closed.
	RemoveUnsupportedInlineImages bool
}

// RedactOutcome reports one successful redaction.
type RedactOutcome struct {
	PageCount          int
	TargetCount        int
	Matched            int
	SizeBytes          int64
	Report             pdfedit.RedactReport
	Warnings           []string
	SecondaryTextCheck string
}

// RedactPreviewOutcome is the bounded read-only preview of one PDF.
type RedactPreviewOutcome struct {
	PageCount   int
	TargetCount int
	MatchCount  int
	Truncated   bool
	Matches     []pdfedit.RedactionMatch
	Warnings    []string
}

type parsedRedactRegion struct {
	page int
	rect pdfedit.Rect
}

type parsedRedactOptions struct {
	options          RedactOptions
	terms            []string
	pageFilter       []int
	regions          []parsedRedactRegion
	hasTextTargets   bool
	hasRegionTargets bool
}

// ValidateRedactOptions validates the option shape, caps, regex syntax, page
// filter and region geometry without opening any PDF.
func ValidateRedactOptions(opts RedactOptions) *PageOpError {
	_, validationErr := parseRedactOptions(opts)
	return validationErr
}

func parseRedactOptions(opts RedactOptions) (*parsedRedactOptions, *PageOpError) {
	for name, value := range map[string]string{
		"terms":   opts.Terms,
		"regions": opts.Regions,
		"pages":   opts.Pages,
	} {
		if runeCount(value) > RedactMaxOptionTextRunes {
			return nil, &PageOpError{
				Code:    ErrorCodeRedactInvalidOptions,
				Message: fmt.Sprintf("options.%s is too long; keep it at most %d characters", name, RedactMaxOptionTextRunes),
			}
		}
		if strings.ContainsRune(value, 0) {
			return nil, &PageOpError{
				Code:    ErrorCodeRedactInvalidOptions,
				Message: fmt.Sprintf("options.%s must not contain NUL bytes", name),
			}
		}
	}

	terms := splitRedactLines(opts.Terms)
	regionLines := splitRedactLines(opts.Regions)
	if len(terms) == 0 && len(regionLines) == 0 {
		return nil, &PageOpError{
			Code:    ErrorCodeRedactInvalidOptions,
			Message: "at least one redaction target is required: add terms, regexes or regions",
		}
	}
	if len(terms) > RedactMaxTerms {
		return nil, &PageOpError{
			Code:    ErrorCodeRedactInvalidOptions,
			Message: fmt.Sprintf("options.terms has %d entries; at most %d are allowed", len(terms), RedactMaxTerms),
		}
	}
	if len(regionLines) > RedactMaxRegions {
		return nil, &PageOpError{
			Code:    ErrorCodeRedactInvalidOptions,
			Message: fmt.Sprintf("options.regions has %d entries; at most %d are allowed", len(regionLines), RedactMaxRegions),
		}
	}

	parsed := &parsedRedactOptions{
		options:          opts,
		terms:            terms,
		hasTextTargets:   len(terms) > 0,
		hasRegionTargets: len(regionLines) > 0,
	}

	for index, term := range terms {
		line := index + 1
		if opts.UseRegex {
			if runeCount(term) > RedactMaxRegexRunes {
				return nil, &PageOpError{
					Code:    ErrorCodeRedactInvalidTarget,
					Message: fmt.Sprintf("options.terms line %d is a regex longer than %d characters", line, RedactMaxRegexRunes),
				}
			}
			compiled, compileErr := regexp.Compile(term)
			if compileErr != nil {
				return nil, &PageOpError{
					Code:    ErrorCodeRedactInvalidTarget,
					Message: fmt.Sprintf("options.terms line %d is not a valid regular expression: %v", line, compileErr),
					Cause:   compileErr,
				}
			}
			if compiled.MatchString("") {
				return nil, &PageOpError{
					Code:    ErrorCodeRedactInvalidTarget,
					Message: fmt.Sprintf("options.terms line %d is a regular expression that matches empty text", line),
				}
			}
			continue
		}
		if runeCount(term) > RedactMaxTermRunes {
			return nil, &PageOpError{
				Code:    ErrorCodeRedactInvalidOptions,
				Message: fmt.Sprintf("options.terms line %d is longer than %d characters", line, RedactMaxTermRunes),
			}
		}
	}

	if strings.TrimSpace(opts.Pages) != "" {
		pages, pagesErr := parseRedactPageFilter(opts.Pages)
		if pagesErr != nil {
			return nil, pagesErr
		}
		parsed.pageFilter = pages
	}

	for index, line := range regionLines {
		region, regionErr := parseRedactRegion(line, index+1)
		if regionErr != nil {
			return nil, regionErr
		}
		parsed.regions = append(parsed.regions, region)
	}

	pageCount := 1
	if len(parsed.pageFilter) > 0 {
		pageCount = len(parsed.pageFilter)
	}
	targetCount := len(parsed.terms)*pageCount + len(parsed.regions)
	if targetCount > RedactMaxTargets {
		return nil, &PageOpError{
			Code:    ErrorCodeRedactLimit,
			Message: fmt.Sprintf("the request expands to %d targets; at most %d are allowed", targetCount, RedactMaxTargets),
			Details: map[string]any{"targets": targetCount, "limit": RedactMaxTargets},
		}
	}

	return parsed, nil
}

func runeCount(value string) int {
	return len([]rune(value))
}

func splitRedactLines(raw string) []string {
	if strings.TrimSpace(raw) == "" {
		return nil
	}
	lines := make([]string, 0)
	for _, line := range strings.Split(raw, "\n") {
		trimmed := strings.TrimSpace(line)
		if trimmed == "" {
			continue
		}
		lines = append(lines, trimmed)
	}
	return lines
}

func parseRedactPageFilter(raw string) ([]int, *PageOpError) {
	trimmed := strings.TrimSpace(raw)
	ranges, rangeErr := ParseSplitRanges(trimmed)
	if rangeErr != nil {
		return nil, &PageOpError{
			Code:    ErrorCodeRedactInvalidOptions,
			Message: fmt.Sprintf("options.pages is invalid: %s", rangeErr.Message),
			Cause:   rangeErr,
		}
	}
	pages := make([]int, 0)
	for _, pageRange := range ranges {
		for page := pageRange.Start; page <= pageRange.End; page++ {
			pages = append(pages, page)
			if len(pages) > RedactMaxPagesFilter {
				return nil, &PageOpError{
					Code:    ErrorCodeRedactInvalidOptions,
					Message: fmt.Sprintf("options.pages selects more than %d pages", RedactMaxPagesFilter),
				}
			}
		}
	}
	return pages, nil
}

func parseRedactRegion(line string, lineNumber int) (parsedRedactRegion, *PageOpError) {
	fields := strings.Split(line, ",")
	if len(fields) != 5 {
		return parsedRedactRegion{}, &PageOpError{
			Code:    ErrorCodeRedactInvalidTarget,
			Message: fmt.Sprintf("options.regions line %d must use: page,x,y,width,height", lineNumber),
		}
	}
	page, pageErr := strconv.Atoi(strings.TrimSpace(fields[0]))
	if pageErr != nil || page < 1 {
		return parsedRedactRegion{}, &PageOpError{
			Code:    ErrorCodeRedactInvalidTarget,
			Message: fmt.Sprintf("options.regions line %d needs a 1-based integer page", lineNumber),
			Cause:   pageErr,
		}
	}
	values := make([]float64, 4)
	for index, field := range fields[1:] {
		value, parseErr := strconv.ParseFloat(strings.TrimSpace(field), 64)
		if parseErr != nil || math.IsNaN(value) || math.IsInf(value, 0) || math.Abs(value) > RedactMaxRegionCoordinate {
			return parsedRedactRegion{}, &PageOpError{
				Code:    ErrorCodeRedactInvalidTarget,
				Message: fmt.Sprintf("options.regions line %d has an invalid number", lineNumber),
				Cause:   parseErr,
			}
		}
		values[index] = value
	}
	x, y, width, height := values[0], values[1], values[2], values[3]
	if width <= 0 || height <= 0 {
		return parsedRedactRegion{}, &PageOpError{
			Code:    ErrorCodeRedactInvalidTarget,
			Message: fmt.Sprintf("options.regions line %d needs positive width and height", lineNumber),
		}
	}
	x2, y2 := x+width, y+height
	if math.IsNaN(x2) || math.IsInf(x2, 0) || math.IsNaN(y2) || math.IsInf(y2, 0) {
		return parsedRedactRegion{}, &PageOpError{
			Code:    ErrorCodeRedactInvalidTarget,
			Message: fmt.Sprintf("options.regions line %d has an invalid rectangle", lineNumber),
		}
	}
	return parsedRedactRegion{
		page: page,
		rect: pdfedit.Rect{X1: x, Y1: y, X2: x2, Y2: y2},
	}, nil
}

func (p *parsedRedactOptions) libraryTargets() []pdfedit.RedactTarget {
	targets := make([]pdfedit.RedactTarget, 0, len(p.terms)*(len(p.pageFilter)+1)+len(p.regions))
	textPages := p.pageFilter
	if len(textPages) == 0 {
		textPages = []int{0}
	}
	for _, term := range p.terms {
		for _, page := range textPages {
			if p.options.UseRegex {
				targets = append(targets, pdfedit.RedactTarget{Page: page, Regex: term})
				continue
			}
			targets = append(targets, pdfedit.RedactTarget{Page: page, Term: term})
		}
	}
	for _, region := range p.regions {
		rect := region.rect
		targets = append(targets, pdfedit.RedactTarget{Page: region.page, Rect: &rect})
	}
	return targets
}

func (p *parsedRedactOptions) libraryOptions() pdfedit.RedactOptions {
	policy := pdfedit.OptionalContentRefuse
	if p.options.StripHiddenLayers {
		policy = pdfedit.OptionalContentStripHidden
	}
	return pdfedit.RedactOptions{
		Targets:                       p.libraryTargets(),
		OptionalContent:               policy,
		RemoveUnsupportedImages:       p.options.RemoveUnsupportedImages,
		RemoveUnsupportedInlineImages: p.options.RemoveUnsupportedInlineImages,
	}
}

func readRedactInput(inputPath string) ([]byte, *PageOpError) {
	trimmed := strings.TrimSpace(inputPath)
	info, statErr := os.Stat(trimmed)
	if statErr != nil {
		return nil, &PageOpError{
			Code:    ErrorCodeInvalidInputPDF,
			Message: fmt.Sprintf("input PDF is not accessible: %s", filepath.Base(trimmed)),
			Cause:   statErr,
		}
	}
	if info.Size() > RedactMaxInputBytes {
		return nil, &PageOpError{
			Code:    ErrorCodeRedactLimit,
			Message: fmt.Sprintf("%s is too large to redact (limit %d bytes)", filepath.Base(trimmed), RedactMaxInputBytes),
			Details: map[string]any{"sizeBytes": info.Size(), "limitBytes": RedactMaxInputBytes},
		}
	}
	data, readErr := os.ReadFile(trimmed)
	if readErr != nil {
		return nil, &PageOpError{
			Code:    ErrorCodeInvalidInputPDF,
			Message: fmt.Sprintf("the input PDF could not be read: %s", filepath.Base(trimmed)),
			Cause:   readErr,
		}
	}
	if len(data) == 0 {
		return nil, &PageOpError{
			Code:    ErrorCodeInvalidInputPDF,
			Message: fmt.Sprintf("the input PDF is empty: %s", filepath.Base(trimmed)),
		}
	}
	return data, nil
}

// PreviewRedactFile returns the read-only match preview for one PDF using
// pdfedit.FindMatches. It never writes and bounds the returned matches.
func PreviewRedactFile(inputPath string, opts RedactOptions) (RedactPreviewOutcome, *PageOpError) {
	outcome := RedactPreviewOutcome{}
	parsed, optionErr := parseRedactOptions(opts)
	if optionErr != nil {
		return outcome, optionErr
	}
	if inputErr := ValidatePageOpInput(inputPath); inputErr != nil {
		return outcome, inputErr
	}
	data, readErr := readRedactInput(inputPath)
	if readErr != nil {
		return outcome, readErr
	}
	libOpts := parsed.libraryOptions()
	matches, matchErr := pdfedit.FindMatches(data, libOpts)
	if matchErr != nil {
		return outcome, mapRedactError(matchErr)
	}
	doc, openErr := pdfedit.Open(data)
	if openErr != nil {
		return outcome, mapRedactError(openErr)
	}

	outcome.PageCount = doc.PageCount()
	outcome.TargetCount = len(libOpts.Targets)
	outcome.MatchCount = len(matches)
	outcome.Truncated = len(matches) > RedactPreviewMaxMatches
	if outcome.Truncated {
		matches = matches[:RedactPreviewMaxMatches]
	}
	outcome.Matches = append([]pdfedit.RedactionMatch(nil), matches...)
	outcome.Warnings = make([]string, 0, 2)
	if parsed.hasRegionTargets {
		outcome.Warnings = append(outcome.Warnings, redactPreviewRegionWarning)
	}
	if outcome.Truncated {
		outcome.Warnings = append(outcome.Warnings, fmt.Sprintf("Only the first %d matches are shown; narrow the targets to see fewer results.", RedactPreviewMaxMatches))
	}
	return outcome, nil
}

// RedactPDF redacts inputPath into a new outputPath using pdfedit.Redact. The
// returned bytes are verified by the engine and reopened by FileForge before
// staging, optionally cross-checked with pdftotext for literal terms, and
// published atomically. The input is never modified and an existing output is
// never overwritten.
func RedactPDF(ctx context.Context, inputPath, outputPath string, opts RedactOptions) (RedactOutcome, *PageOpError) {
	outcome := RedactOutcome{SecondaryTextCheck: "not-applicable"}
	if ctxErr := ctx.Err(); ctxErr != nil {
		return outcome, pageOpCanceled("redaction canceled", ctxErr)
	}
	parsed, optionErr := parseRedactOptions(opts)
	if optionErr != nil {
		return outcome, optionErr
	}
	if inputErr := ValidatePageOpInput(inputPath); inputErr != nil {
		return outcome, inputErr
	}
	if outputErr := validatePageOpFileOutput(inputPath, outputPath); outputErr != nil {
		return outcome, outputErr
	}
	data, readErr := readRedactInput(inputPath)
	if readErr != nil {
		return outcome, readErr
	}

	libOpts := parsed.libraryOptions()
	matches, matchErr := pdfedit.FindMatches(data, libOpts)
	if matchErr != nil {
		return outcome, mapRedactError(matchErr)
	}

	out, report, redactErr := pdfedit.Redact(data, libOpts)
	if redactErr != nil {
		return outcome, mapRedactError(redactErr)
	}
	if len(out) == 0 || report == nil {
		return outcome, &PageOpError{
			Code:    ErrorCodeRedactVerifyFailed,
			Message: "the redaction engine returned no verified output",
		}
	}
	if !report.Verified || !report.Verification.Passed {
		return outcome, redactVerificationError("the redacted output failed the engine verification", report.Verification)
	}
	reopened, openErr := pdfedit.Open(out)
	if openErr != nil {
		return outcome, &PageOpError{
			Code:    ErrorCodeRedactVerifyFailed,
			Message: "the redacted output could not be reopened for verification",
			Cause:   openErr,
		}
	}
	if reopened.PageCount() != report.Pages || reopened.PageCount() < 1 {
		return outcome, &PageOpError{
			Code:    ErrorCodeRedactVerifyFailed,
			Message: fmt.Sprintf("the redacted output has %d page(s); expected %d", reopened.PageCount(), report.Pages),
			Details: map[string]any{"expected": report.Pages, "actual": reopened.PageCount()},
		}
	}
	// Zero-match policy: a configured term/regex target that removed no glyphs
	// fails the item before anything is published. Stripping a hidden optional
	// content layer counts as an effective redaction for text targets because
	// preview does not inspect hidden marked content.
	if parsed.hasTextTargets && report.GlyphsRemoved == 0 && report.HiddenLayersStripped == 0 {
		return outcome, &PageOpError{
			Code:    ErrorCodeRedactNoMatches,
			Message: fmt.Sprintf("no redaction text targets matched in %s; check the terms, regexes and pages filter", filepath.Base(inputPath)),
			Details: map[string]any{"matched": 0, "targets": len(libOpts.Targets)},
		}
	}

	stagedPath, stageErr := createRedactTemp(outputPath)
	if stageErr != nil {
		return outcome, stageErr
	}
	defer func() { _ = os.Remove(stagedPath) }()
	if writeErr := writeRedactStage(inputPath, stagedPath, out); writeErr != nil {
		return outcome, writeErr
	}

	warnings := boundedRedactWarnings(report.Warnings)
	secondaryCheck := "not-applicable"
	if parsed.hasTextTargets && !opts.UseRegex {
		var secondaryWarning string
		var leakErr *PageOpError
		secondaryCheck, secondaryWarning, leakErr = redactSecondaryTextCheck(ctx, parsed, stagedPath, report.Pages, inputPath)
		if leakErr != nil {
			return outcome, leakErr
		}
		if secondaryWarning != "" {
			warnings = appendBoundedWarning(warnings, secondaryWarning)
		}
	}
	if !parsed.hasTextTargets && parsed.hasRegionTargets && redactReportHasNoContentChange(report) {
		warnings = appendBoundedWarning(warnings, "No page content intersected the region targets; only document sanitization was applied.")
	}

	if ctxErr := ctx.Err(); ctxErr != nil {
		return outcome, pageOpCanceled("redaction canceled", ctxErr)
	}
	if _, statErr := os.Stat(outputPath); statErr == nil {
		return outcome, &PageOpError{
			Code:    ErrorCodeOutputAlreadyExists,
			Message: fmt.Sprintf("output already exists: %s", outputPath),
		}
	} else if !errors.Is(statErr, os.ErrNotExist) {
		return outcome, &PageOpError{
			Code:    ErrorCodeOutputDirNotWritable,
			Message: fmt.Sprintf("output path is not accessible: %s", outputPath),
			Cause:   statErr,
		}
	}
	if renameErr := os.Rename(stagedPath, outputPath); renameErr != nil {
		return outcome, &PageOpError{
			Code:    ErrorCodeRedactFailed,
			Message: "failed to publish the redacted PDF",
			Cause:   renameErr,
		}
	}
	info, statErr := os.Stat(outputPath)
	if statErr != nil {
		return outcome, &PageOpError{
			Code:    ErrorCodeRedactFailed,
			Message: "failed to inspect the redacted PDF",
			Cause:   statErr,
		}
	}

	outcome = RedactOutcome{
		PageCount:          report.Pages,
		TargetCount:        len(libOpts.Targets),
		Matched:            len(matches),
		SizeBytes:          info.Size(),
		Report:             *report,
		Warnings:           warnings,
		SecondaryTextCheck: secondaryCheck,
	}
	return outcome, nil
}

func redactVerificationError(message string, verification pdfedit.RedactionVerification) *PageOpError {
	issues := verification.Issues
	if len(issues) > RedactMaxVerificationIssues {
		issues = issues[:RedactMaxVerificationIssues]
	}
	issuesCopy := append([]string(nil), issues...)
	return &PageOpError{
		Code:    ErrorCodeRedactVerifyFailed,
		Message: message,
		Details: map[string]any{
			"verification": map[string]any{
				"passed":               verification.Passed,
				"textTargetsAbsent":    verification.TextTargetsAbsent,
				"regionTargetsClear":   verification.RegionTargetsClear,
				"sanitizationVerified": verification.SanitizationVerified,
				"pagesPreserved":       verification.PagesPreserved,
				"contentReadable":      verification.ContentReadable,
				"unchangedPages":       verification.UnchangedPages,
				"issues":               issuesCopy,
			},
		},
	}
}

func createRedactTemp(outputPath string) (string, *PageOpError) {
	dir := filepath.Dir(outputPath)
	file, err := os.CreateTemp(dir, ".fileforge-redact-*.pdf")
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

func writeRedactStage(inputPath, stagedPath string, data []byte) *PageOpError {
	staged, err := os.OpenFile(stagedPath, os.O_WRONLY|os.O_TRUNC, 0o600)
	if err != nil {
		return &PageOpError{
			Code:    ErrorCodeRedactFailed,
			Message: "failed to prepare the redacted PDF",
			Cause:   err,
		}
	}
	if _, err := staged.Write(data); err != nil {
		_ = staged.Close()
		return &PageOpError{
			Code:    ErrorCodeRedactFailed,
			Message: "failed to write the redacted PDF",
			Cause:   err,
		}
	}
	if err := staged.Sync(); err != nil {
		_ = staged.Close()
		return &PageOpError{
			Code:    ErrorCodeRedactFailed,
			Message: "failed to flush the redacted PDF",
			Cause:   err,
		}
	}
	if err := staged.Chmod(outputFilePermissions(inputPath)); err != nil {
		_ = staged.Close()
		return &PageOpError{
			Code:    ErrorCodeRedactFailed,
			Message: "failed to set the redacted PDF permissions",
			Cause:   err,
		}
	}
	if err := staged.Close(); err != nil {
		return &PageOpError{
			Code:    ErrorCodeRedactFailed,
			Message: "failed to close the redacted PDF",
			Cause:   err,
		}
	}
	return nil
}

// redactSecondaryTextCheck cross-checks literal term targets with pdftotext
// when the binary is installed. A leaked literal term fails closed; a missing
// binary is skipped and an invocation failure is recorded as a warning because
// the engine verification already passed. It returns a page index and never
// echoes the term value.
func redactSecondaryTextCheck(ctx context.Context, parsed *parsedRedactOptions, stagedPath string, pageCount int, inputPath string) (string, string, *PageOpError) {
	binaryPath, lookErr := redactLookPath("pdftotext")
	if lookErr != nil || strings.TrimSpace(binaryPath) == "" {
		return "skipped", "", nil
	}
	captured, truncated, exitCode, runErr := redactRunTextCheck(ctx, binaryPath, stagedPath)
	if runErr != nil {
		if ctxErr := ctx.Err(); ctxErr != nil {
			return "warning", "", pageOpCanceled("redaction canceled", ctxErr)
		}
		if exitCode == -1 && errors.Is(runErr, exec.ErrNotFound) {
			return "skipped", "", nil
		}
		return "warning", fmt.Sprintf("Secondary pdftotext check could not run for %s; the engine verification still passed.", filepath.Base(inputPath)), nil
	}
	if truncated {
		return "warning", "Secondary pdftotext check output was truncated; only the captured pages were cross-checked.", nil
	}

	pages := strings.Split(captured, "\f")
	scope := parsed.pageFilter
	if len(scope) == 0 {
		generated := make([]int, 0, pageCount)
		for page := 1; page <= pageCount; page++ {
			generated = append(generated, page)
		}
		scope = generated
	}
	for _, term := range parsed.terms {
		for _, page := range scope {
			if page < 1 || page > len(pages) {
				continue
			}
			if strings.Contains(pages[page-1], term) {
				return "failed", "", &PageOpError{
					Code:    ErrorCodeRedactVerifyFailed,
					Message: "secondary pdftotext check found a redacted term in the output",
					Details: map[string]any{"page": page, "secondaryTextCheck": "failed"},
				}
			}
		}
	}
	return "passed", "", nil
}

func boundedRedactWarnings(warnings []pdfedit.RedactWarning) []string {
	out := make([]string, 0, len(warnings))
	for _, warning := range warnings {
		if len(out) >= RedactMaxWarnings {
			out = append(out, fmt.Sprintf("%d additional warning(s) omitted.", len(warnings)-RedactMaxWarnings))
			break
		}
		message := strings.TrimSpace(warning.Message)
		var formatted string
		switch {
		case warning.Page > 0 && message != "":
			formatted = fmt.Sprintf("%s (page %d): %s", warning.Code, warning.Page, message)
		case warning.Page > 0:
			formatted = fmt.Sprintf("%s (page %d)", warning.Code, warning.Page)
		case message != "":
			formatted = fmt.Sprintf("%s: %s", warning.Code, message)
		default:
			formatted = string(warning.Code)
		}
		out = append(out, formatted)
	}
	return out
}

func appendBoundedWarning(warnings []string, warning string) []string {
	if len(warnings) >= RedactMaxWarnings {
		return warnings
	}
	return append(warnings, warning)
}

func redactReportHasNoContentChange(report *pdfedit.RedactReport) bool {
	if report == nil {
		return false
	}
	return report.GlyphsRemoved == 0 &&
		report.PathsNeutralized == 0 &&
		report.ShadingsNeutralized == 0 &&
		report.InlineImagesRemoved == 0 &&
		report.ImagesRemoved == 0 &&
		report.ImagesBlanked == 0 &&
		report.FormsRedacted == 0 &&
		report.HiddenLayersStripped == 0
}

func mapRedactError(err error) *PageOpError {
	switch {
	case err == nil:
		return nil
	case errors.Is(err, pdfedit.ErrRedactOptionalContent):
		return &PageOpError{
			Code:    ErrorCodeRedactOptionalContent,
			Message: "the PDF contains hidden or undetermined optional content; enable stripHiddenLayers to remove hidden layers (undetermined visibility still fails closed)",
			Cause:   err,
		}
	case errors.Is(err, pdfedit.ErrRedactEncrypted),
		errors.Is(err, pdfedit.ErrEncrypted),
		errors.Is(err, pdfedit.ErrWrongPassword):
		return &PageOpError{
			Code:    ErrorCodeRedactEncrypted,
			Message: "the PDF is encrypted and cannot be redacted; decrypt it with PDF Protect first",
			Cause:   err,
		}
	case errors.Is(err, pdfedit.ErrRedactInvalidTarget):
		return &PageOpError{
			Code:    ErrorCodeRedactInvalidTarget,
			Message: "the redaction target is invalid for this PDF",
			Cause:   err,
		}
	case errors.Is(err, pdfedit.ErrRedactUnsupported):
		return &PageOpError{
			Code:    ErrorCodeRedactUnsupported,
			Message: "the PDF contains content that cannot be redacted safely (for example Type3 or vertical text, unsupported images or inline images)",
			Cause:   err,
		}
	case errors.Is(err, pdfedit.ErrRedactLimit), errors.Is(err, pdfedit.ErrTextLimit):
		return &PageOpError{
			Code:    ErrorCodeRedactLimit,
			Message: "the PDF exceeds a redaction resource limit",
			Cause:   err,
		}
	case errors.Is(err, pdfedit.ErrRedactVerification):
		return &PageOpError{
			Code:    ErrorCodeRedactVerifyFailed,
			Message: "the redacted output failed verification",
			Cause:   err,
		}
	case errors.Is(err, pdfedit.ErrInvalidDocument):
		return &PageOpError{
			Code:    ErrorCodeInvalidInputPDF,
			Message: "the input is not a valid PDF",
			Cause:   err,
		}
	default:
		return &PageOpError{
			Code:    ErrorCodeRedactFailed,
			Message: "the PDF could not be redacted",
			Cause:   err,
		}
	}
}
