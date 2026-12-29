package engine

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"reflect"
	"strings"

	"fileforge-desktop/internal/platform/fsx"

	"github.com/IvanDec0/go-pdfgen/pdfedit"
)

// PDF page labels set or clear the catalog /PageLabels number tree. Labels
// change only the page numbers viewers display; page content, bookmarks and
// links are untouched. The tool validates every range against the real page
// count, refuses encrypted inputs without a password flow, stages the output
// and reopens it to prove the labels match before publishing atomically.

const (
	PageLabelsModeSet   = "set"
	PageLabelsModeClear = "clear"

	PageLabelsMaxRanges      = 100
	PageLabelsMaxRangesBytes = 64 * 1024

	ErrorCodePageLabelsInvalidOptions      = "PDF_PAGE_LABELS_INVALID_OPTIONS"
	ErrorCodePageLabelsInvalidRanges       = "PDF_PAGE_LABELS_INVALID_RANGES"
	ErrorCodePageLabelsPageOutOfBounds     = "PDF_PAGE_LABELS_PAGE_OUT_OF_BOUNDS"
	ErrorCodePageLabelsEncrypted           = "PDF_PAGE_LABELS_ENCRYPTED"
	ErrorCodePageLabelsInvalidInput        = "PDF_PAGE_LABELS_INVALID_INPUT"
	ErrorCodePageLabelsFailed              = "PDF_PAGE_LABELS_FAILED"
	ErrorCodePageLabelsOutputDirInvalid    = "PDF_PAGE_LABELS_OUTPUT_DIR_INVALID"
	ErrorCodePageLabelsOutputExists        = "PDF_PAGE_LABELS_OUTPUT_EXISTS"
	ErrorCodePageLabelsOutputWriteFailed   = "PDF_PAGE_LABELS_OUTPUT_WRITE_FAILED"
	ErrorCodePageLabelsVerifyFailed        = "PDF_PAGE_LABELS_VERIFY_FAILED"
	ErrorCodePageLabelsExecutionMissingRes = "PDF_PAGE_LABELS_EXECUTION_MISSING_RESULT"

	pageLabelsTempPattern = ".fileforge-page-labels-*.pdf"
)

// PageLabelsError is a typed page-label failure with a stable detail code.
type PageLabelsError struct {
	Code    string
	Message string
	Details map[string]any
	Cause   error
}

func (e *PageLabelsError) Error() string {
	if e == nil {
		return ""
	}
	if e.Cause == nil {
		return e.Message
	}

	return fmt.Sprintf("%s: %v", e.Message, e.Cause)
}

func (e *PageLabelsError) Unwrap() error {
	if e == nil {
		return nil
	}

	return e.Cause
}

func pageLabelsError(code, message string) *PageLabelsError {
	return &PageLabelsError{Code: code, Message: message}
}

// PageLabelsOptions is one page-label request as received from the tool layer.
// Ranges is a JSON array of {startPage, style, prefix, startNumber} objects;
// startPage is 1-based in the option and converted to zero-based for pdfedit.
type PageLabelsOptions struct {
	Mode   string
	Ranges string
}

// PageLabelsRange is one normalized range in the user-facing shape (1-based
// startPage and startNumber defaulted to 1). It is echoed in job details.
type PageLabelsRange struct {
	StartPage   int    `json:"startPage"`
	Style       string `json:"style"`
	Prefix      string `json:"prefix"`
	StartNumber int    `json:"startNumber"`
}

// PageLabelsPlan is the validated page-label request used by the tool and the
// engine.
type PageLabelsPlan struct {
	Mode   string
	Ranges []PageLabelsRange
}

// PageLabelsOutcome describes one successful page-label update.
type PageLabelsOutcome struct {
	Mode       string
	PageCount  int
	RangeCount int
	Ranges     []PageLabelsRange
	SizeBytes  int64
}

type pageLabelRangeJSON struct {
	StartPage   int    `json:"startPage"`
	Style       string `json:"style"`
	Prefix      string `json:"prefix"`
	StartNumber int    `json:"startNumber"`
}

// NormalizePageLabelsMode applies the default set mode and rejects unknown
// values.
func NormalizePageLabelsMode(mode string) (string, *PageLabelsError) {
	trimmed := strings.ToLower(strings.TrimSpace(mode))
	if trimmed == "" {
		return PageLabelsModeSet, nil
	}
	switch trimmed {
	case PageLabelsModeSet, PageLabelsModeClear:
		return trimmed, nil
	default:
		return "", &PageLabelsError{
			Code:    ErrorCodePageLabelsInvalidOptions,
			Message: "options.mode must be set or clear",
			Details: map[string]any{"mode": mode},
		}
	}
}

// ParsePageLabelsOptions validates the mode and range JSON without opening a
// PDF. It enforces JSON shape, caps, ordering, styles, non-empty label
// definitions and start numbers.
func ParsePageLabelsOptions(options PageLabelsOptions) (PageLabelsPlan, *PageLabelsError) {
	mode, modeErr := NormalizePageLabelsMode(options.Mode)
	if modeErr != nil {
		return PageLabelsPlan{}, modeErr
	}

	raw := strings.TrimSpace(options.Ranges)
	if raw == "" {
		if mode == PageLabelsModeClear {
			return PageLabelsPlan{Mode: mode, Ranges: make([]PageLabelsRange, 0)}, nil
		}
		return PageLabelsPlan{}, pageLabelsError(
			ErrorCodePageLabelsInvalidRanges,
			"options.ranges must include at least one range in set mode",
		)
	}
	if len(raw) > PageLabelsMaxRangesBytes {
		return PageLabelsPlan{}, &PageLabelsError{
			Code:    ErrorCodePageLabelsInvalidRanges,
			Message: fmt.Sprintf("options.ranges is too large; keep it at most %d bytes", PageLabelsMaxRangesBytes),
			Details: map[string]any{"bytes": len(raw), "limit": PageLabelsMaxRangesBytes},
		}
	}
	if !strings.HasPrefix(raw, "[") {
		return PageLabelsPlan{}, pageLabelsError(
			ErrorCodePageLabelsInvalidRanges,
			"options.ranges must be a JSON array",
		)
	}

	decoder := json.NewDecoder(strings.NewReader(raw))
	decoder.DisallowUnknownFields()
	var decoded []pageLabelRangeJSON
	if err := decoder.Decode(&decoded); err != nil {
		return PageLabelsPlan{}, &PageLabelsError{
			Code:    ErrorCodePageLabelsInvalidRanges,
			Message: "options.ranges is not a valid JSON array of range objects",
			Details: map[string]any{"reason": boundedPageLabelsReason(err)},
			Cause:   err,
		}
	}
	var trailing any
	if err := decoder.Decode(&trailing); err != io.EOF {
		return PageLabelsPlan{}, pageLabelsError(
			ErrorCodePageLabelsInvalidRanges,
			"options.ranges must contain a single JSON array",
		)
	}

	if mode == PageLabelsModeClear {
		if len(decoded) > 0 {
			return PageLabelsPlan{}, pageLabelsError(
				ErrorCodePageLabelsInvalidRanges,
				"options.ranges must be empty in clear mode",
			)
		}
		return PageLabelsPlan{Mode: mode, Ranges: make([]PageLabelsRange, 0)}, nil
	}
	if len(decoded) == 0 {
		return PageLabelsPlan{}, pageLabelsError(
			ErrorCodePageLabelsInvalidRanges,
			"options.ranges must include at least one range in set mode",
		)
	}
	if len(decoded) > PageLabelsMaxRanges {
		return PageLabelsPlan{}, &PageLabelsError{
			Code:    ErrorCodePageLabelsInvalidRanges,
			Message: fmt.Sprintf("options.ranges has %d entries; at most %d are allowed", len(decoded), PageLabelsMaxRanges),
			Details: map[string]any{"count": len(decoded), "limit": PageLabelsMaxRanges},
		}
	}

	ranges := make([]PageLabelsRange, 0, len(decoded))
	previousStart := 0
	for index, rawRange := range decoded {
		if rawRange.StartPage < 1 {
			return PageLabelsPlan{}, &PageLabelsError{
				Code:    ErrorCodePageLabelsInvalidRanges,
				Message: fmt.Sprintf("range %d startPage must be 1 or greater", index+1),
				Details: map[string]any{"index": index, "startPage": rawRange.StartPage},
			}
		}
		if index > 0 && rawRange.StartPage <= previousStart {
			return PageLabelsPlan{}, &PageLabelsError{
				Code:    ErrorCodePageLabelsInvalidRanges,
				Message: "ranges must be sorted with strictly increasing, unique startPage values",
				Details: map[string]any{"index": index, "startPage": rawRange.StartPage},
			}
		}
		previousStart = rawRange.StartPage

		if !validPageLabelsStyle(rawRange.Style) {
			return PageLabelsPlan{}, &PageLabelsError{
				Code:    ErrorCodePageLabelsInvalidRanges,
				Message: fmt.Sprintf("range %d has an unsupported style %q; use D, R, r, A, a or empty", index+1, rawRange.Style),
				Details: map[string]any{"index": index, "style": rawRange.Style},
			}
		}
		if rawRange.Style == "" && rawRange.Prefix == "" {
			return PageLabelsPlan{}, &PageLabelsError{
				Code:    ErrorCodePageLabelsInvalidRanges,
				Message: fmt.Sprintf("range %d needs a style or a prefix", index+1),
				Details: map[string]any{"index": index},
			}
		}
		if rawRange.StartNumber < 0 {
			return PageLabelsPlan{}, &PageLabelsError{
				Code:    ErrorCodePageLabelsInvalidRanges,
				Message: fmt.Sprintf("range %d startNumber must be 0 or greater", index+1),
				Details: map[string]any{"index": index, "startNumber": rawRange.StartNumber},
			}
		}

		startNumber := rawRange.StartNumber
		if rawRange.Style == "" || startNumber == 0 {
			startNumber = 1
		}
		ranges = append(ranges, PageLabelsRange{
			StartPage:   rawRange.StartPage,
			Style:       rawRange.Style,
			Prefix:      rawRange.Prefix,
			StartNumber: startNumber,
		})
	}

	return PageLabelsPlan{Mode: mode, Ranges: ranges}, nil
}

func validPageLabelsStyle(style string) bool {
	switch style {
	case "", pdfedit.PageLabelStyleDecimal, pdfedit.PageLabelStyleRomanUpper,
		pdfedit.PageLabelStyleRomanLower, pdfedit.PageLabelStyleAlphaUpper,
		pdfedit.PageLabelStyleAlphaLower:
		return true
	default:
		return false
	}
}

// ValidatePageLabelsPageBounds rejects every startPage beyond the document's
// page count. startPage is 1-based.
func ValidatePageLabelsPageBounds(plan PageLabelsPlan, pageCount int) *PageLabelsError {
	if plan.Mode != PageLabelsModeSet {
		return nil
	}
	for _, r := range plan.Ranges {
		if r.StartPage > pageCount {
			return &PageLabelsError{
				Code:    ErrorCodePageLabelsPageOutOfBounds,
				Message: fmt.Sprintf("startPage %d is beyond the PDF page count %d", r.StartPage, pageCount),
				Details: map[string]any{"startPage": r.StartPage, "pageCount": pageCount},
			}
		}
	}

	return nil
}

// InspectPageLabelsInput validates the input path, refuses encrypted PDFs and
// returns the page count.
func InspectPageLabelsInput(inputPath string) (int, *PageLabelsError) {
	trimmed := strings.TrimSpace(inputPath)
	if trimmed == "" {
		return 0, pageLabelsError(ErrorCodePageLabelsInvalidInput, "inputPath is required")
	}
	if !isPDFPath(trimmed) {
		return 0, pageLabelsError(ErrorCodePageLabelsInvalidInput, fmt.Sprintf("input file must be .pdf: %s", filepath.Base(trimmed)))
	}
	info, statErr := os.Stat(trimmed)
	if statErr != nil {
		if errors.Is(statErr, os.ErrNotExist) {
			return 0, &PageLabelsError{
				Code:    ErrorCodePageLabelsInvalidInput,
				Message: fmt.Sprintf("input PDF was not found: %s", filepath.Base(trimmed)),
				Cause:   statErr,
			}
		}
		return 0, &PageLabelsError{
			Code:    ErrorCodePageLabelsInvalidInput,
			Message: fmt.Sprintf("input PDF is not accessible: %s", filepath.Base(trimmed)),
			Cause:   statErr,
		}
	}
	if info.IsDir() {
		return 0, pageLabelsError(ErrorCodePageLabelsInvalidInput, fmt.Sprintf("input path is a directory: %s", filepath.Base(trimmed)))
	}

	doc, openErr := pdfedit.OpenFile(trimmed)
	if openErr != nil {
		return 0, mapPageLabelsOpenError(trimmed, openErr)
	}
	if doc.Encrypted() {
		return 0, pageLabelsEncryptedError(trimmed)
	}
	pageCount := doc.PageCount()
	if pageCount < 1 {
		return 0, pageLabelsError(ErrorCodePageLabelsInvalidInput, fmt.Sprintf("the PDF has no pages: %s", filepath.Base(trimmed)))
	}

	return pageCount, nil
}

func mapPageLabelsOpenError(inputPath string, err error) *PageLabelsError {
	name := filepath.Base(strings.TrimSpace(inputPath))
	if errors.Is(err, pdfedit.ErrEncrypted) || errors.Is(err, pdfedit.ErrWrongPassword) || pageOpErrorIsProtected(err) {
		return &PageLabelsError{
			Code:    ErrorCodePageLabelsEncrypted,
			Message: fmt.Sprintf("%s is password-protected; unlock it and try again", name),
			Cause:   err,
		}
	}

	return &PageLabelsError{
		Code:    ErrorCodePageLabelsInvalidInput,
		Message: fmt.Sprintf("unable to read %s as a PDF", name),
		Details: map[string]any{"reason": boundedPageLabelsReason(err)},
		Cause:   err,
	}
}

func pageLabelsEncryptedError(inputPath string) *PageLabelsError {
	return pageLabelsError(
		ErrorCodePageLabelsEncrypted,
		fmt.Sprintf("%s is password-protected; unlock it and try again", filepath.Base(strings.TrimSpace(inputPath))),
	)
}

// UpdatePageLabels sets or clears the page labels of inputPath and writes a
// verified copy to outputPath with a staged atomic publish. The input file is
// never modified and an existing output is never overwritten.
func UpdatePageLabels(ctx context.Context, inputPath, outputPath string, options PageLabelsOptions) (PageLabelsOutcome, *PageLabelsError) {
	if ctx == nil {
		ctx = context.Background()
	}
	if ctxErr := ctx.Err(); ctxErr != nil {
		return PageLabelsOutcome{}, &PageLabelsError{Code: "CANCELED", Message: "page labels canceled", Cause: ctxErr}
	}

	plan, planErr := ParsePageLabelsOptions(options)
	if planErr != nil {
		return PageLabelsOutcome{}, planErr
	}

	pageCount, countErr := InspectPageLabelsInput(inputPath)
	if countErr != nil {
		return PageLabelsOutcome{}, countErr
	}
	if boundsErr := ValidatePageLabelsPageBounds(plan, pageCount); boundsErr != nil {
		return PageLabelsOutcome{}, boundsErr
	}

	trimmedInput := strings.TrimSpace(inputPath)
	trimmedOutput := strings.TrimSpace(outputPath)
	if trimmedOutput == "" {
		return PageLabelsOutcome{}, pageLabelsError(ErrorCodePageLabelsOutputWriteFailed, "outputPath is required")
	}
	if fsx.NormalizePathKey(trimmedInput) == fsx.NormalizePathKey(trimmedOutput) {
		return PageLabelsOutcome{}, &PageLabelsError{
			Code:    ErrorCodePageLabelsOutputExists,
			Message: "output path cannot match the input path",
			Details: map[string]any{"outputPath": trimmedOutput},
		}
	}
	if _, statErr := os.Stat(trimmedOutput); statErr == nil {
		return PageLabelsOutcome{}, &PageLabelsError{
			Code:    ErrorCodePageLabelsOutputExists,
			Message: fmt.Sprintf("output already exists: %s", filepath.Base(trimmedOutput)),
			Details: map[string]any{"outputPath": trimmedOutput},
		}
	} else if !errors.Is(statErr, os.ErrNotExist) {
		return PageLabelsOutcome{}, &PageLabelsError{
			Code:    ErrorCodePageLabelsOutputWriteFailed,
			Message: fmt.Sprintf("output path is not accessible: %s", filepath.Base(trimmedOutput)),
			Cause:   statErr,
		}
	}

	doc, openErr := pdfedit.OpenFile(trimmedInput)
	if openErr != nil {
		return PageLabelsOutcome{}, mapPageLabelsOpenError(trimmedInput, openErr)
	}
	if doc.Encrypted() {
		return PageLabelsOutcome{}, pageLabelsEncryptedError(trimmedInput)
	}

	switch plan.Mode {
	case PageLabelsModeClear:
		if clearErr := doc.ClearPageLabels(); clearErr != nil {
			return PageLabelsOutcome{}, &PageLabelsError{
				Code:    ErrorCodePageLabelsFailed,
				Message: fmt.Sprintf("failed to clear page labels on %s", filepath.Base(trimmedInput)),
				Cause:   clearErr,
			}
		}
	default:
		if setErr := doc.SetPageLabels(plan.libraryRanges()); setErr != nil {
			code := ErrorCodePageLabelsFailed
			if errors.Is(setErr, pdfedit.ErrInvalidPageLabel) {
				code = ErrorCodePageLabelsInvalidRanges
			}
			return PageLabelsOutcome{}, &PageLabelsError{
				Code:    code,
				Message: fmt.Sprintf("failed to set page labels on %s", filepath.Base(trimmedInput)),
				Details: map[string]any{"reason": boundedPageLabelsReason(setErr)},
				Cause:   setErr,
			}
		}
	}

	payload, bytesErr := doc.Bytes(pdfedit.SaveOptions{})
	if bytesErr != nil {
		return PageLabelsOutcome{}, &PageLabelsError{
			Code:    ErrorCodePageLabelsFailed,
			Message: fmt.Sprintf("failed to write page-labeled PDF: %s", filepath.Base(trimmedInput)),
			Cause:   bytesErr,
		}
	}
	if len(payload) == 0 {
		return PageLabelsOutcome{}, pageLabelsError(ErrorCodePageLabelsVerifyFailed, "the page-labeled output is empty")
	}
	if verifyErr := verifyPageLabelsData(payload, plan, pageCount); verifyErr != nil {
		return PageLabelsOutcome{}, verifyErr
	}

	if ctxErr := ctx.Err(); ctxErr != nil {
		return PageLabelsOutcome{}, &PageLabelsError{Code: "CANCELED", Message: "page labels canceled", Cause: ctxErr}
	}

	tempFile, tempErr := os.CreateTemp(filepath.Dir(trimmedOutput), pageLabelsTempPattern)
	if tempErr != nil {
		return PageLabelsOutcome{}, &PageLabelsError{
			Code:    ErrorCodePageLabelsOutputWriteFailed,
			Message: "could not prepare the page-labeled output",
			Cause:   tempErr,
		}
	}
	tempPath := tempFile.Name()
	published := false
	defer func() {
		if !published {
			_ = os.Remove(tempPath)
		}
	}()
	if _, writeErr := tempFile.Write(payload); writeErr != nil {
		_ = tempFile.Close()
		return PageLabelsOutcome{}, &PageLabelsError{
			Code:    ErrorCodePageLabelsOutputWriteFailed,
			Message: "the page-labeled output could not be written",
			Cause:   writeErr,
		}
	}
	if chmodErr := tempFile.Chmod(0o644); chmodErr != nil {
		_ = tempFile.Close()
		return PageLabelsOutcome{}, &PageLabelsError{
			Code:    ErrorCodePageLabelsOutputWriteFailed,
			Message: "the page-labeled output permissions could not be set",
			Cause:   chmodErr,
		}
	}
	if closeErr := tempFile.Close(); closeErr != nil {
		return PageLabelsOutcome{}, &PageLabelsError{
			Code:    ErrorCodePageLabelsOutputWriteFailed,
			Message: "the page-labeled output could not be closed",
			Cause:   closeErr,
		}
	}

	if ctxErr := ctx.Err(); ctxErr != nil {
		return PageLabelsOutcome{}, &PageLabelsError{Code: "CANCELED", Message: "page labels canceled", Cause: ctxErr}
	}
	if _, statErr := os.Stat(trimmedOutput); statErr == nil {
		return PageLabelsOutcome{}, &PageLabelsError{
			Code:    ErrorCodePageLabelsOutputExists,
			Message: fmt.Sprintf("output already exists: %s", filepath.Base(trimmedOutput)),
			Details: map[string]any{"outputPath": trimmedOutput},
		}
	} else if !errors.Is(statErr, os.ErrNotExist) {
		return PageLabelsOutcome{}, &PageLabelsError{
			Code:    ErrorCodePageLabelsOutputWriteFailed,
			Message: "output path is not accessible",
			Cause:   statErr,
		}
	}
	if renameErr := os.Rename(tempPath, trimmedOutput); renameErr != nil {
		return PageLabelsOutcome{}, &PageLabelsError{
			Code:    ErrorCodePageLabelsFailed,
			Message: "the page-labeled PDF could not be moved into place",
			Cause:   renameErr,
		}
	}
	published = true

	info, statErr := os.Stat(trimmedOutput)
	if statErr != nil {
		return PageLabelsOutcome{}, &PageLabelsError{
			Code:    ErrorCodePageLabelsFailed,
			Message: "failed to inspect the page-labeled PDF",
			Cause:   statErr,
		}
	}

	ranges := make([]PageLabelsRange, len(plan.Ranges))
	copy(ranges, plan.Ranges)
	return PageLabelsOutcome{
		Mode:       plan.Mode,
		PageCount:  pageCount,
		RangeCount: len(plan.Ranges),
		Ranges:     ranges,
		SizeBytes:  info.Size(),
	}, nil
}

func (plan PageLabelsPlan) libraryRanges() []pdfedit.PageLabelRange {
	ranges := make([]pdfedit.PageLabelRange, 0, len(plan.Ranges))
	if plan.Mode != PageLabelsModeSet {
		return ranges
	}
	for _, r := range plan.Ranges {
		ranges = append(ranges, pdfedit.PageLabelRange{
			StartPage:   r.StartPage - 1,
			Style:       r.Style,
			Prefix:      r.Prefix,
			StartNumber: r.StartNumber,
		})
	}

	return ranges
}

func verifyPageLabelsData(payload []byte, plan PageLabelsPlan, pageCount int) *PageLabelsError {
	reopened, openErr := pdfedit.Open(payload)
	if openErr != nil {
		return &PageLabelsError{
			Code:    ErrorCodePageLabelsVerifyFailed,
			Message: "the page-labeled output could not be reopened for verification",
			Cause:   openErr,
		}
	}
	if reopened.PageCount() != pageCount {
		return &PageLabelsError{
			Code:    ErrorCodePageLabelsVerifyFailed,
			Message: fmt.Sprintf("the page-labeled output has %d page(s); expected %d", reopened.PageCount(), pageCount),
			Details: map[string]any{"expected": pageCount, "actual": reopened.PageCount()},
		}
	}
	got, labelsErr := reopened.PageLabels()
	if labelsErr != nil {
		return &PageLabelsError{
			Code:    ErrorCodePageLabelsVerifyFailed,
			Message: "the page-labeled output has unreadable page labels",
			Cause:   labelsErr,
		}
	}
	gotNormalized := normalizePageLabelsForCompare(got)
	if !reflect.DeepEqual(gotNormalized, plan.libraryRanges()) {
		return &PageLabelsError{
			Code:    ErrorCodePageLabelsVerifyFailed,
			Message: "the page-labeled output does not match the requested page labels",
			Details: map[string]any{"expected": plan.Ranges, "actualCount": len(gotNormalized)},
		}
	}

	return nil
}

func normalizePageLabelsForCompare(ranges []pdfedit.PageLabelRange) []pdfedit.PageLabelRange {
	normalized := make([]pdfedit.PageLabelRange, 0, len(ranges))
	for _, r := range ranges {
		startNumber := r.StartNumber
		if r.Style == "" || startNumber == 0 {
			startNumber = 1
		}
		normalized = append(normalized, pdfedit.PageLabelRange{
			StartPage:   r.StartPage,
			Style:       r.Style,
			Prefix:      r.Prefix,
			StartNumber: startNumber,
		})
	}

	return normalized
}

func boundedPageLabelsReason(err error) string {
	if err == nil {
		return ""
	}
	reason := strings.Join(strings.Fields(err.Error()), " ")
	if runes := []rune(reason); len(runes) > 200 {
		reason = string(runes[:200]) + "..."
	}

	return reason
}
