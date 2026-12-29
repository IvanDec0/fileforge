package engine

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"image"
	"image/color"
	"image/draw"
	"image/png"
	"math"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/IvanDec0/go-vips/vips"
)

// PDF comparison: two PDFs are matched page by page (page N of the base against
// page N of the revised document). Text comparison extracts one page at a time
// with `pdftotext -layout` and builds line hunks; visual comparison renders one
// page pair at a time with `pdftoppm -png` and compares the pixels with
// go-vips. Pages are processed sequentially so peak memory holds one page pair
// plus the optional diff image, never the whole document.
//
// Policy decisions that the report and the tool contract state explicitly:
//   - Pages are matched by page number, not by content.
//   - Pages that exist in only one PDF are reported as added or removed and are
//     neither text-diffed nor rendered.
//   - A page-size mismatch is not a failure: the smaller page is padded with
//     white at the top-left so the content origin stays aligned, and the page
//     reports sizeMismatch plus both original pixel sizes.
//   - A diff PNG is written only when at least one pixel exceeds the threshold;
//     identical pages carry an empty diffImage field and no file. The PNG uses
//     an opaque white background with changed pixels highlighted in red.

const (
	CompareModeText   = "text"
	CompareModeVisual = "visual"
	CompareModeBoth   = "both"

	CompareDefaultMode      = CompareModeBoth
	CompareDefaultDPI       = 120
	CompareMinDPI           = 72
	CompareMaxDPI           = 200
	CompareDefaultThreshold = 24
	CompareMinThreshold     = 0
	CompareMaxThreshold     = 255
	CompareMaxPages         = 200
	CompareMaxPagePixels    = 12_000_000
	CompareMaxPageLines     = 2000
	CompareMaxHunks         = 200
	CompareMaxLineRunes     = 500
	compareReportSchema     = 1
	compareReportFile       = "report.json"
	compareDiffDir          = "diff"
	compareDiffFileFormat   = "page-%04d.png"
	compareTempDirPattern   = "fileforge-compare-*"
)

const (
	ErrorCodeCompareInputCount        = "PDF_COMPARE_INPUT_COUNT"
	ErrorCodeCompareInputInvalid      = "PDF_COMPARE_INPUT_INVALID"
	ErrorCodeCompareEncrypted         = "PDF_COMPARE_ENCRYPTED"
	ErrorCodeCompareModeInvalid       = "PDF_COMPARE_MODE_INVALID"
	ErrorCodeCompareDPIInvalid        = "PDF_COMPARE_DPI_INVALID"
	ErrorCodeCompareThresholdInvalid  = "PDF_COMPARE_THRESHOLD_INVALID"
	ErrorCodeCompareOptionInvalid     = "PDF_COMPARE_OPTION_INVALID"
	ErrorCodeComparePageLimit         = "PDF_COMPARE_PAGE_LIMIT"
	ErrorCodeComparePageTooLarge      = "PDF_COMPARE_PAGE_TOO_LARGE"
	ErrorCodeComparePDFToTextMissing  = "PDF_COMPARE_PDFTOTEXT_MISSING"
	ErrorCodeComparePDFToPPMissing    = "PDF_COMPARE_PDFTOPPM_MISSING"
	ErrorCodeCompareTextFailed        = "PDF_COMPARE_TEXT_FAILED"
	ErrorCodeCompareRenderFailed      = "PDF_COMPARE_RENDER_FAILED"
	ErrorCodeCompareDiffFailed        = "PDF_COMPARE_DIFF_FAILED"
	ErrorCodeCompareOutputWriteFailed = "PDF_COMPARE_OUTPUT_WRITE_FAILED"
	ErrorCodeComparePublishFailed     = "PDF_COMPARE_PUBLISH_FAILED"
	ErrorCodeCompareVerifyFailed      = "PDF_COMPARE_VERIFY_FAILED"
	ErrorCodeCompareExecutionMissing  = "PDF_COMPARE_EXECUTION_MISSING_RESULT"
)

// compareLookPath resolves poppler binaries. It is a package variable so tests
// can simulate a machine without pdftotext or pdftoppm.
var compareLookPath = exec.LookPath

// CompareError is a typed failure with a stable detail code the tool layer maps
// to a canonical JobError.
type CompareError struct {
	Code    string
	Message string
	Details map[string]any
	Cause   error
}

func (e *CompareError) Error() string {
	if e == nil {
		return ""
	}
	if e.Cause == nil {
		return e.Message
	}

	return fmt.Sprintf("%s: %v", e.Message, e.Cause)
}

func (e *CompareError) Unwrap() error {
	if e == nil {
		return nil
	}

	return e.Cause
}

// CompareOptions is one validated comparison request. Threshold 0 is an
// explicit exact-pixel comparison; callers that want the UI default use
// CompareDefaultThreshold.
type CompareOptions struct {
	Mode             string
	VisualDPI        int
	Threshold        int
	IgnoreWhitespace bool
}

// NormalizeCompareMode applies the default modes and rejects unknown values.
func NormalizeCompareMode(mode string) (string, *CompareError) {
	trimmed := strings.ToLower(strings.TrimSpace(mode))
	if trimmed == "" {
		return CompareDefaultMode, nil
	}
	switch trimmed {
	case CompareModeText, CompareModeVisual, CompareModeBoth:
		return trimmed, nil
	default:
		return "", &CompareError{
			Code:    ErrorCodeCompareModeInvalid,
			Message: "mode must be text, visual or both",
			Details: map[string]any{"mode": mode},
		}
	}
}

// NormalizeCompareOptions applies the documented defaults and rejects values
// outside the supported bounds.
func NormalizeCompareOptions(options CompareOptions) (CompareOptions, *CompareError) {
	mode, modeErr := NormalizeCompareMode(options.Mode)
	if modeErr != nil {
		return CompareOptions{}, modeErr
	}

	dpi := options.VisualDPI
	if dpi == 0 {
		dpi = CompareDefaultDPI
	}
	if dpi < CompareMinDPI || dpi > CompareMaxDPI {
		return CompareOptions{}, &CompareError{
			Code:    ErrorCodeCompareDPIInvalid,
			Message: fmt.Sprintf("visualDpi must be between %d and %d", CompareMinDPI, CompareMaxDPI),
			Details: map[string]any{"visualDpi": options.VisualDPI},
		}
	}

	if options.Threshold < CompareMinThreshold || options.Threshold > CompareMaxThreshold {
		return CompareOptions{}, &CompareError{
			Code:    ErrorCodeCompareThresholdInvalid,
			Message: fmt.Sprintf("threshold must be between %d and %d", CompareMinThreshold, CompareMaxThreshold),
			Details: map[string]any{"threshold": options.Threshold},
		}
	}

	return CompareOptions{
		Mode:             mode,
		VisualDPI:        dpi,
		Threshold:        options.Threshold,
		IgnoreWhitespace: options.IgnoreWhitespace,
	}, nil
}

func compareNeedsText(mode string) bool {
	return mode == CompareModeText || mode == CompareModeBoth
}

func compareNeedsVisual(mode string) bool {
	return mode == CompareModeVisual || mode == CompareModeBoth
}

// CheckCompareRuntime verifies the binaries the chosen mode needs. Only the
// selected mode is checked, so text mode works without pdftoppm and visual
// mode works without pdftotext.
func CheckCompareRuntime(mode string) *CompareError {
	normalized, modeErr := NormalizeCompareMode(mode)
	if modeErr != nil {
		return modeErr
	}
	if compareNeedsText(normalized) {
		if _, err := compareLookPath("pdftotext"); err != nil {
			return &CompareError{
				Code:    ErrorCodeComparePDFToTextMissing,
				Message: "pdftotext is not installed; install poppler-utils to compare PDF text",
				Details: map[string]any{"binary": "pdftotext"},
				Cause:   err,
			}
		}
	}
	if compareNeedsVisual(normalized) {
		if _, err := compareLookPath("pdftoppm"); err != nil {
			return &CompareError{
				Code:    ErrorCodeComparePDFToPPMissing,
				Message: "pdftoppm is not installed; install poppler-utils to compare PDF pages visually",
				Details: map[string]any{"binary": "pdftoppm"},
				Cause:   err,
			}
		}
	}

	return nil
}

// CompareDocumentInfo is the geometry and identity of one comparison input.
type CompareDocumentInfo struct {
	Path      string
	Name      string
	PageCount int
	Pages     []RenderPage
}

// InspectCompareDocument opens one input, rejects encryption, malformed files,
// page-limit violations and (for visual modes) page sizes that would allocate
// too much pixel memory.
func InspectCompareDocument(ctx context.Context, inputPath string, visual bool, dpi int) (CompareDocumentInfo, *CompareError) {
	if ctx == nil {
		ctx = context.Background()
	}
	if ctxErr := ctx.Err(); ctxErr != nil {
		return CompareDocumentInfo{}, &CompareError{Code: "CANCELED", Message: "compare canceled", Cause: ctxErr}
	}

	trimmed := strings.TrimSpace(inputPath)
	if trimmed == "" {
		return CompareDocumentInfo{}, &CompareError{Code: ErrorCodeCompareInputInvalid, Message: "inputPath is required"}
	}

	document, readErr := ReadRenderDocument(ctx, trimmed, "")
	if readErr != nil {
		return CompareDocumentInfo{}, mapCompareInputError(trimmed, readErr)
	}
	if document.PageCount > CompareMaxPages {
		return CompareDocumentInfo{}, &CompareError{
			Code:    ErrorCodeComparePageLimit,
			Message: fmt.Sprintf("%s has %d pages; PDF compare is limited to %d pages per document", filepath.Base(trimmed), document.PageCount, CompareMaxPages),
			Details: map[string]any{"pageCount": document.PageCount, "limit": CompareMaxPages},
		}
	}
	if visual {
		if dpi < CompareMinDPI || dpi > CompareMaxDPI {
			dpi = CompareDefaultDPI
		}
		for _, page := range document.Pages {
			width, height := RenderPageSize(page, dpi)
			pixels := int64(width) * int64(height)
			if pixels > CompareMaxPagePixels {
				return CompareDocumentInfo{}, &CompareError{
					Code:    ErrorCodeComparePageTooLarge,
					Message: fmt.Sprintf("page %d of %s renders to %dx%d px at %d DPI, above the %d pixel limit", page.Number, filepath.Base(trimmed), width, height, dpi, CompareMaxPagePixels),
					Details: map[string]any{
						"page":   page.Number,
						"width":  width,
						"height": height,
						"dpi":    dpi,
						"pixels": pixels,
						"limit":  CompareMaxPagePixels,
					},
				}
			}
		}
	}

	return CompareDocumentInfo{
		Path:      trimmed,
		Name:      filepath.Base(trimmed),
		PageCount: document.PageCount,
		Pages:     document.Pages,
	}, nil
}

func mapCompareInputError(inputPath string, readErr *PageOpError) *CompareError {
	name := filepath.Base(inputPath)
	if readErr == nil {
		return &CompareError{Code: ErrorCodeCompareInputInvalid, Message: fmt.Sprintf("unable to read %s", name)}
	}
	switch readErr.Code {
	case "CANCELED":
		return &CompareError{Code: "CANCELED", Message: "compare canceled", Cause: readErr}
	case ErrorCodeProtectedInputPDF:
		return &CompareError{
			Code:    ErrorCodeCompareEncrypted,
			Message: fmt.Sprintf("%s is password-protected; unlock it and try again", name),
			Cause:   readErr,
		}
	}
	details := map[string]any{"reason": readErr.Message}
	for key, value := range readErr.Details {
		details[key] = value
	}

	return &CompareError{
		Code:    ErrorCodeCompareInputInvalid,
		Message: fmt.Sprintf("unable to read %s", name),
		Details: details,
		Cause:   readErr,
	}
}

// CompareRequest names the two PDFs and the directory the report and diff
// images are written into. The tool stages a fresh directory and publishes it
// atomically after ComparePDFs returns.
type CompareRequest struct {
	BasePath    string
	RevisedPath string
	OutputDir   string
}

// CompareProgress reports one completed page. Current counts completed pages
// out of Total (the larger of the two page counts).
type CompareProgress struct {
	Current int
	Total   int
	Stage   string
	Message string
}

// CompareBounds is the inclusive pixel rectangle of changed pixels. X and Y
// start at the top-left of the rendered page.
type CompareBounds struct {
	X      int `json:"x"`
	Y      int `json:"y"`
	Width  int `json:"width"`
	Height int `json:"height"`
}

// VisualMetrics is the go-vips comparison result serialized in the report.
// PSNR is nil when the pages are pixel-identical (PSNR is +Inf), because JSON
// has no infinity value.
type VisualMetrics struct {
	MAE        float64        `json:"mae"`
	RMSE       float64        `json:"rmse"`
	PSNR       *float64       `json:"psnr"`
	SSIM       float64        `json:"ssim"`
	DiffPixels int            `json:"diffPixels"`
	DiffRatio  float64        `json:"diffRatio"`
	DiffBounds *CompareBounds `json:"diffBounds,omitempty"`
}

// VisualDiff is the visual comparison result for one page pair.
type VisualDiff struct {
	Compared      bool           `json:"compared"`
	SizeMismatch  bool           `json:"sizeMismatch,omitempty"`
	BaseWidth     int            `json:"baseWidth,omitempty"`
	BaseHeight    int            `json:"baseHeight,omitempty"`
	RevisedWidth  int            `json:"revisedWidth,omitempty"`
	RevisedHeight int            `json:"revisedHeight,omitempty"`
	Width         int            `json:"width,omitempty"`
	Height        int            `json:"height,omitempty"`
	DPI           int            `json:"dpi,omitempty"`
	Metrics       *VisualMetrics `json:"metrics,omitempty"`
	DiffImage     string         `json:"diffImage,omitempty"`
}

// TextHunk is one contiguous block of added, removed or changed lines. Line
// numbers are 1-based and inclusive.
type TextHunk struct {
	Kind         string   `json:"kind"`
	BaseStart    int      `json:"baseStart,omitempty"`
	BaseEnd      int      `json:"baseEnd,omitempty"`
	RevisedStart int      `json:"revisedStart,omitempty"`
	RevisedEnd   int      `json:"revisedEnd,omitempty"`
	BaseLines    []string `json:"baseLines,omitempty"`
	RevisedLines []string `json:"revisedLines,omitempty"`
}

// TextDiff is the line-level difference of one page pair. AddedLines counts
// lines in added hunks, RemovedLines lines in removed hunks, and ChangedLines
// the larger side of every changed hunk.
type TextDiff struct {
	Changed      bool       `json:"changed"`
	BaseLines    int        `json:"baseLines"`
	RevisedLines int        `json:"revisedLines"`
	AddedLines   int        `json:"addedLines"`
	RemovedLines int        `json:"removedLines"`
	ChangedLines int        `json:"changedLines"`
	Hunks        []TextHunk `json:"hunks"`
	Truncated    bool       `json:"truncated,omitempty"`
}

// ComparePage is one page slot of the report. Status is "compared" when both
// documents have the page, "added" when only the revised PDF has it, and
// "removed" when only the base PDF has it.
type ComparePage struct {
	Page     int         `json:"page"`
	Status   string      `json:"status"`
	Added    bool        `json:"added,omitempty"`
	Removed  bool        `json:"removed,omitempty"`
	Text     *TextDiff   `json:"text,omitempty"`
	Visual   *VisualDiff `json:"visual,omitempty"`
	Warnings []string    `json:"warnings,omitempty"`
}

// CompareInputReport identifies an input by base file name only: the report
// never leaks absolute paths.
type CompareInputReport struct {
	Name      string `json:"name"`
	PageCount int    `json:"pageCount"`
}

// CompareReportOptions echoes the normalized comparison options.
type CompareReportOptions struct {
	VisualDPI        int  `json:"visualDpi"`
	Threshold        int  `json:"threshold"`
	IgnoreWhitespace bool `json:"ignoreWhitespace"`
}

// CompareSummary aggregates the per-page results.
type CompareSummary struct {
	PagesCompared       int  `json:"pagesCompared"`
	PagesAdded          int  `json:"pagesAdded"`
	PagesRemoved        int  `json:"pagesRemoved"`
	TextChangedPages    int  `json:"textChangedPages"`
	TextAddedLines      int  `json:"textAddedLines"`
	TextRemovedLines    int  `json:"textRemovedLines"`
	TextChangedLines    int  `json:"textChangedLines"`
	TextHunks           int  `json:"textHunks"`
	VisualComparedPages int  `json:"visualComparedPages"`
	VisualChangedPages  int  `json:"visualChangedPages"`
	SizeMismatchPages   int  `json:"sizeMismatchPages"`
	DiffImages          int  `json:"diffImages"`
	Identical           bool `json:"identical"`
}

// CompareReport is the report.json schema. Ordering is deterministic: fixed
// struct field order, pages in ascending page order, hunks in document order,
// and no timestamps, absolute paths or run-specific identifiers.
type CompareReport struct {
	SchemaVersion int                  `json:"schemaVersion"`
	Mode          string               `json:"mode"`
	Options       CompareReportOptions `json:"options"`
	Base          CompareInputReport   `json:"base"`
	Revised       CompareInputReport   `json:"revised"`
	Summary       CompareSummary       `json:"summary"`
	Pages         []ComparePage        `json:"pages"`
	Warnings      []string             `json:"warnings,omitempty"`
}

// CompareOutput is what ComparePDFs produced. DiffFiles are relative to
// OutputDir and use forward slashes.
type CompareOutput struct {
	Report     CompareReport
	ReportPath string
	DiffFiles  []string
}

// ComparePDFs compares req.BasePath (original) against req.RevisedPath
// (revised) and writes report.json plus any diff/page-NNNN.png files into
// req.OutputDir. Pages run sequentially and cancellation is checked between
// pages and propagated to the child commands through ctx.
func ComparePDFs(ctx context.Context, runner CommandRunner, req CompareRequest, options CompareOptions, onProgress func(CompareProgress)) (CompareOutput, *CompareError) {
	if ctx == nil {
		ctx = context.Background()
	}
	if ctxErr := ctx.Err(); ctxErr != nil {
		return CompareOutput{}, &CompareError{Code: "CANCELED", Message: "compare canceled", Cause: ctxErr}
	}

	normalized, optionErr := NormalizeCompareOptions(options)
	if optionErr != nil {
		return CompareOutput{}, optionErr
	}

	basePath := strings.TrimSpace(req.BasePath)
	revisedPath := strings.TrimSpace(req.RevisedPath)
	outputDir := strings.TrimSpace(req.OutputDir)
	if basePath == "" || revisedPath == "" {
		return CompareOutput{}, &CompareError{
			Code:    ErrorCodeCompareInputCount,
			Message: "two PDF inputs are required: original first, revised second",
		}
	}
	if outputDir == "" {
		return CompareOutput{}, &CompareError{
			Code:    ErrorCodeCompareOptionInvalid,
			Message: "outputDir is required",
		}
	}

	if runtimeErr := CheckCompareRuntime(normalized.Mode); runtimeErr != nil {
		return CompareOutput{}, runtimeErr
	}

	visual := compareNeedsVisual(normalized.Mode)
	baseInfo, baseErr := InspectCompareDocument(ctx, basePath, visual, normalized.VisualDPI)
	if baseErr != nil {
		return CompareOutput{}, baseErr
	}
	revisedInfo, revisedErr := InspectCompareDocument(ctx, revisedPath, visual, normalized.VisualDPI)
	if revisedErr != nil {
		return CompareOutput{}, revisedErr
	}

	if err := os.MkdirAll(outputDir, 0o755); err != nil {
		return CompareOutput{}, &CompareError{
			Code:    ErrorCodeCompareOutputWriteFailed,
			Message: "could not prepare the compare output folder",
			Cause:   err,
		}
	}

	tempDir, tempErr := os.MkdirTemp("", compareTempDirPattern)
	if tempErr != nil {
		return CompareOutput{}, &CompareError{
			Code:    ErrorCodeCompareRenderFailed,
			Message: "could not create the compare workspace",
			Cause:   tempErr,
		}
	}
	defer func() {
		_ = os.RemoveAll(tempDir)
	}()

	resolvedRunner := resolveCommandRunner(runner)

	report := CompareReport{
		SchemaVersion: compareReportSchema,
		Mode:          normalized.Mode,
		Options: CompareReportOptions{
			VisualDPI:        normalized.VisualDPI,
			Threshold:        normalized.Threshold,
			IgnoreWhitespace: normalized.IgnoreWhitespace,
		},
		Base: CompareInputReport{
			Name:      baseInfo.Name,
			PageCount: baseInfo.PageCount,
		},
		Revised: CompareInputReport{
			Name:      revisedInfo.Name,
			PageCount: revisedInfo.PageCount,
		},
		Pages:    make([]ComparePage, 0, max(baseInfo.PageCount, revisedInfo.PageCount)),
		Warnings: make([]string, 0),
	}

	totalPages := max(baseInfo.PageCount, revisedInfo.PageCount)
	diffFiles := make([]string, 0)
	textMode := compareNeedsText(normalized.Mode)

	for page := 1; page <= totalPages; page++ {
		if ctxErr := ctx.Err(); ctxErr != nil {
			return CompareOutput{}, &CompareError{Code: "CANCELED", Message: "compare canceled", Cause: ctxErr}
		}

		pageReport := ComparePage{Page: page, Status: "compared"}
		switch {
		case page > baseInfo.PageCount && page <= revisedInfo.PageCount:
			pageReport.Status = "added"
			pageReport.Added = true
			report.Summary.PagesAdded++
		case page > revisedInfo.PageCount && page <= baseInfo.PageCount:
			pageReport.Status = "removed"
			pageReport.Removed = true
			report.Summary.PagesRemoved++
		default:
			report.Summary.PagesCompared++

			if textMode {
				baseText, textErr := extractComparePageText(ctx, resolvedRunner, basePath, page)
				if textErr != nil {
					return CompareOutput{}, textErr
				}
				revisedText, revisedTextErr := extractComparePageText(ctx, resolvedRunner, revisedPath, page)
				if revisedTextErr != nil {
					return CompareOutput{}, revisedTextErr
				}
				diff, textWarnings := buildCompareTextDiff(baseText, revisedText, normalized.IgnoreWhitespace)
				pageReport.Text = &diff
				pageReport.Warnings = append(pageReport.Warnings, textWarnings...)
				if diff.Changed {
					report.Summary.TextChangedPages++
				}
				report.Summary.TextAddedLines += diff.AddedLines
				report.Summary.TextRemovedLines += diff.RemovedLines
				report.Summary.TextChangedLines += diff.ChangedLines
				report.Summary.TextHunks += len(diff.Hunks)
			}

			if visual {
				visualDiff, visualWarnings, visualErr := compareVisualPage(ctx, resolvedRunner, basePath, revisedPath, page, normalized, tempDir, outputDir)
				if visualErr != nil {
					return CompareOutput{}, visualErr
				}
				pageReport.Visual = visualDiff
				pageReport.Warnings = append(pageReport.Warnings, visualWarnings...)
				report.Summary.VisualComparedPages++
				if visualDiff.Metrics != nil && visualDiff.Metrics.DiffPixels > 0 {
					report.Summary.VisualChangedPages++
				}
				if visualDiff.SizeMismatch {
					report.Summary.SizeMismatchPages++
				}
				if visualDiff.DiffImage != "" {
					report.Summary.DiffImages++
					diffFiles = append(diffFiles, visualDiff.DiffImage)
				}
			}
		}

		report.Pages = append(report.Pages, pageReport)

		if onProgress != nil {
			onProgress(CompareProgress{
				Current: page,
				Total:   totalPages,
				Stage:   "comparing",
				Message: fmt.Sprintf("Compared page %d of %d", page, totalPages),
			})
		}
	}

	report.Summary.Identical = report.Summary.PagesAdded == 0 &&
		report.Summary.PagesRemoved == 0 &&
		report.Summary.TextChangedPages == 0 &&
		report.Summary.VisualChangedPages == 0 &&
		report.Summary.SizeMismatchPages == 0

	reportPath, writeErr := writeCompareReport(outputDir, report)
	if writeErr != nil {
		return CompareOutput{}, writeErr
	}
	if verifyErr := verifyCompareOutput(outputDir, report); verifyErr != nil {
		return CompareOutput{}, verifyErr
	}

	return CompareOutput{
		Report:     report,
		ReportPath: reportPath,
		DiffFiles:  diffFiles,
	}, nil
}

func extractComparePageText(ctx context.Context, runner CommandRunner, inputPath string, page int) (string, *CompareError) {
	if ctxErr := ctx.Err(); ctxErr != nil {
		return "", &CompareError{Code: "CANCELED", Message: "compare canceled", Cause: ctxErr}
	}
	output, runErr := runner.Output(ctx, "pdftotext", []string{
		"-q",
		"-layout",
		"-enc", "UTF-8",
		"-f", strconv.Itoa(page),
		"-l", strconv.Itoa(page),
		inputPath,
		"-",
	})
	if runErr != nil {
		if ctxErr := ctx.Err(); ctxErr != nil {
			return "", &CompareError{Code: "CANCELED", Message: "compare canceled", Cause: ctxErr}
		}
		if isPasswordError(runErr.Error()) {
			return "", &CompareError{
				Code:    ErrorCodeCompareEncrypted,
				Message: fmt.Sprintf("%s is password-protected; unlock it and try again", filepath.Base(inputPath)),
				Cause:   runErr,
			}
		}
		return "", &CompareError{
			Code:    ErrorCodeCompareTextFailed,
			Message: fmt.Sprintf("text of page %d of %s could not be extracted", page, filepath.Base(inputPath)),
			Details: map[string]any{"page": page, "reason": boundedRenderReason("", runErr)},
			Cause:   runErr,
		}
	}

	return strings.ToValidUTF8(string(output), "\uFFFD"), nil
}

func renderComparePage(ctx context.Context, runner CommandRunner, inputPath string, page, dpi int, prefix string) ([]byte, *CompareError) {
	if ctxErr := ctx.Err(); ctxErr != nil {
		return nil, &CompareError{Code: "CANCELED", Message: "compare canceled", Cause: ctxErr}
	}
	_, runErr := runner.Output(ctx, "pdftoppm", []string{
		"-f", strconv.Itoa(page),
		"-l", strconv.Itoa(page),
		"-singlefile",
		"-cropbox",
		"-r", strconv.Itoa(dpi),
		"-png",
		inputPath,
		prefix,
	})
	renderedPath := prefix + ".png"
	defer func() {
		_ = os.Remove(renderedPath)
	}()
	if runErr != nil {
		if ctxErr := ctx.Err(); ctxErr != nil {
			return nil, &CompareError{Code: "CANCELED", Message: "compare canceled", Cause: ctxErr}
		}
		if isPasswordError(runErr.Error()) {
			return nil, &CompareError{
				Code:    ErrorCodeCompareEncrypted,
				Message: fmt.Sprintf("%s is password-protected; unlock it and try again", filepath.Base(inputPath)),
				Cause:   runErr,
			}
		}
		return nil, &CompareError{
			Code:    ErrorCodeCompareRenderFailed,
			Message: fmt.Sprintf("page %d of %s could not be rendered", page, filepath.Base(inputPath)),
			Details: map[string]any{"page": page, "reason": boundedRenderReason("", runErr)},
			Cause:   runErr,
		}
	}

	data, readErr := os.ReadFile(renderedPath)
	if readErr != nil {
		return nil, &CompareError{
			Code:    ErrorCodeCompareRenderFailed,
			Message: fmt.Sprintf("page %d of %s was rendered but could not be read", page, filepath.Base(inputPath)),
			Details: map[string]any{"page": page, "reason": boundedRenderReason("", readErr)},
			Cause:   readErr,
		}
	}
	if len(data) == 0 {
		return nil, &CompareError{
			Code:    ErrorCodeCompareRenderFailed,
			Message: fmt.Sprintf("page %d of %s rendered an empty image", page, filepath.Base(inputPath)),
			Details: map[string]any{"page": page},
		}
	}

	return data, nil
}

func compareVisualPage(
	ctx context.Context,
	runner CommandRunner,
	basePath, revisedPath string,
	page int,
	options CompareOptions,
	tempDir, outputDir string,
) (*VisualDiff, []string, *CompareError) {
	basePrefix := filepath.Join(tempDir, fmt.Sprintf("base-%d", page))
	revisedPrefix := filepath.Join(tempDir, fmt.Sprintf("revised-%d", page))

	baseData, baseErr := renderComparePage(ctx, runner, basePath, page, options.VisualDPI, basePrefix)
	if baseErr != nil {
		return nil, nil, baseErr
	}
	revisedData, revisedErr := renderComparePage(ctx, runner, revisedPath, page, options.VisualDPI, revisedPrefix)
	if revisedErr != nil {
		return nil, nil, revisedErr
	}

	baseConfig, baseDecodeErr := png.DecodeConfig(bytes.NewReader(baseData))
	if baseDecodeErr != nil {
		return nil, nil, &CompareError{
			Code:    ErrorCodeCompareDiffFailed,
			Message: fmt.Sprintf("page %d of %s produced an unreadable image", page, filepath.Base(basePath)),
			Details: map[string]any{"page": page, "reason": boundedRenderReason("", baseDecodeErr)},
			Cause:   baseDecodeErr,
		}
	}
	revisedConfig, revisedDecodeErr := png.DecodeConfig(bytes.NewReader(revisedData))
	if revisedDecodeErr != nil {
		return nil, nil, &CompareError{
			Code:    ErrorCodeCompareDiffFailed,
			Message: fmt.Sprintf("page %d of %s produced an unreadable image", page, filepath.Base(revisedPath)),
			Details: map[string]any{"page": page, "reason": boundedRenderReason("", revisedDecodeErr)},
			Cause:   revisedDecodeErr,
		}
	}

	visual := &VisualDiff{
		Compared:      true,
		BaseWidth:     baseConfig.Width,
		BaseHeight:    baseConfig.Height,
		RevisedWidth:  revisedConfig.Width,
		RevisedHeight: revisedConfig.Height,
		DPI:           options.VisualDPI,
	}
	warnings := make([]string, 0, 1)
	targetWidth := max(baseConfig.Width, revisedConfig.Width)
	targetHeight := max(baseConfig.Height, revisedConfig.Height)
	if baseConfig.Width != revisedConfig.Width || baseConfig.Height != revisedConfig.Height {
		visual.SizeMismatch = true
		warnings = append(warnings, fmt.Sprintf(
			"Page sizes differ (%dx%d vs %dx%d px at %d DPI); the smaller page was padded with white at the top-left before comparison.",
			baseConfig.Width, baseConfig.Height, revisedConfig.Width, revisedConfig.Height, options.VisualDPI,
		))
		paddedBase, basePadErr := padComparePNG(baseData, targetWidth, targetHeight)
		if basePadErr != nil {
			return nil, nil, &CompareError{
				Code:    ErrorCodeCompareDiffFailed,
				Message: fmt.Sprintf("page %d of %s could not be padded for comparison", page, filepath.Base(basePath)),
				Details: map[string]any{"page": page, "reason": boundedRenderReason("", basePadErr)},
				Cause:   basePadErr,
			}
		}
		baseData = paddedBase
		paddedRevised, revisedPadErr := padComparePNG(revisedData, targetWidth, targetHeight)
		if revisedPadErr != nil {
			return nil, nil, &CompareError{
				Code:    ErrorCodeCompareDiffFailed,
				Message: fmt.Sprintf("page %d of %s could not be padded for comparison", page, filepath.Base(revisedPath)),
				Details: map[string]any{"page": page, "reason": boundedRenderReason("", revisedPadErr)},
				Cause:   revisedPadErr,
			}
		}
		revisedData = paddedRevised
	}

	diffBackground := vips.ColorWhite
	result, compareErr := vips.Compare(baseData, revisedData, vips.CompareOptions{
		Threshold:      options.Threshold,
		ComputeDiff:    true,
		DiffBackground: &diffBackground,
	})
	if compareErr != nil {
		return nil, nil, &CompareError{
			Code:    ErrorCodeCompareDiffFailed,
			Message: fmt.Sprintf("page %d could not be compared", page),
			Details: map[string]any{"page": page, "reason": boundedRenderReason("", compareErr)},
			Cause:   compareErr,
		}
	}
	if result.Diff != nil {
		defer func() {
			_ = result.Diff.Close()
		}()
	}

	visual.Width = result.Width
	visual.Height = result.Height
	metrics := &VisualMetrics{
		MAE:        result.MAE,
		RMSE:       result.RMSE,
		SSIM:       result.SSIM,
		DiffPixels: result.DiffPixels,
		DiffRatio:  result.DiffRatio,
	}
	if !math.IsInf(result.PSNR, 1) && !math.IsNaN(result.PSNR) {
		psnr := result.PSNR
		metrics.PSNR = &psnr
	}
	if result.DiffPixels > 0 {
		bounds := result.DiffBounds
		metrics.DiffBounds = &CompareBounds{
			X:      bounds.Min.X,
			Y:      bounds.Min.Y,
			Width:  bounds.Dx(),
			Height: bounds.Dy(),
		}
	}
	visual.Metrics = metrics

	if result.DiffPixels > 0 && result.Diff != nil {
		relative := filepath.ToSlash(filepath.Join(compareDiffDir, fmt.Sprintf(compareDiffFileFormat, page)))
		if mkdirErr := os.MkdirAll(filepath.Join(outputDir, compareDiffDir), 0o755); mkdirErr != nil {
			return nil, nil, &CompareError{
				Code:    ErrorCodeCompareOutputWriteFailed,
				Message: "could not prepare the diff image folder",
				Cause:   mkdirErr,
			}
		}
		diffPath := filepath.Join(outputDir, filepath.FromSlash(relative))
		if saveErr := result.Diff.SaveFile(diffPath, vips.Options{Type: vips.FormatPNG}); saveErr != nil {
			return nil, nil, &CompareError{
				Code:    ErrorCodeCompareOutputWriteFailed,
				Message: fmt.Sprintf("diff image for page %d could not be written", page),
				Details: map[string]any{"page": page, "reason": boundedRenderReason("", saveErr)},
				Cause:   saveErr,
			}
		}
		visual.DiffImage = relative
	}

	return visual, warnings, nil
}

// padComparePNG places a decoded PNG at the top-left of a white canvas of
// targetWidth x targetHeight. It is only called when the page sizes differ.
func padComparePNG(data []byte, targetWidth, targetHeight int) ([]byte, error) {
	source, err := png.Decode(bytes.NewReader(data))
	if err != nil {
		return nil, err
	}
	canvas := image.NewRGBA(image.Rect(0, 0, targetWidth, targetHeight))
	white := image.NewUniform(color.White)
	draw.Draw(canvas, canvas.Bounds(), white, image.Point{}, draw.Src)
	draw.Draw(canvas, source.Bounds(), source, source.Bounds().Min, draw.Over)

	var buffer bytes.Buffer
	if encodeErr := png.Encode(&buffer, canvas); encodeErr != nil {
		return nil, encodeErr
	}

	return buffer.Bytes(), nil
}

func writeCompareReport(outputDir string, report CompareReport) (string, *CompareError) {
	payload, marshalErr := json.MarshalIndent(report, "", "  ")
	if marshalErr != nil {
		return "", &CompareError{
			Code:    ErrorCodeCompareOutputWriteFailed,
			Message: "compare report could not be encoded",
			Cause:   marshalErr,
		}
	}
	payload = append(payload, '\n')

	reportPath := filepath.Join(outputDir, compareReportFile)
	tempPath := reportPath + ".tmp"
	if writeErr := os.WriteFile(tempPath, payload, 0o644); writeErr != nil {
		return "", &CompareError{
			Code:    ErrorCodeCompareOutputWriteFailed,
			Message: "compare report could not be written",
			Cause:   writeErr,
		}
	}
	if renameErr := os.Rename(tempPath, reportPath); renameErr != nil {
		_ = os.Remove(tempPath)
		return "", &CompareError{
			Code:    ErrorCodeCompareOutputWriteFailed,
			Message: "compare report could not be moved into place",
			Cause:   renameErr,
		}
	}

	return reportPath, nil
}

// verifyCompareOutput proves the written report and every referenced diff image
// exist, are non-empty and decode as PNG before the tool publishes the folder.
func verifyCompareOutput(outputDir string, report CompareReport) *CompareError {
	reportPath := filepath.Join(outputDir, compareReportFile)
	info, statErr := os.Stat(reportPath)
	if statErr != nil || !info.Mode().IsRegular() || info.Size() == 0 {
		return &CompareError{
			Code:    ErrorCodeCompareVerifyFailed,
			Message: "the compare report is missing or empty",
			Cause:   statErr,
		}
	}
	payload, readErr := os.ReadFile(reportPath)
	if readErr != nil {
		return &CompareError{
			Code:    ErrorCodeCompareVerifyFailed,
			Message: "the compare report could not be read back",
			Cause:   readErr,
		}
	}
	var decoded CompareReport
	if decodeErr := json.Unmarshal(payload, &decoded); decodeErr != nil {
		return &CompareError{
			Code:    ErrorCodeCompareVerifyFailed,
			Message: "the compare report is not valid JSON",
			Cause:   decodeErr,
		}
	}

	for _, page := range report.Pages {
		if page.Visual == nil || page.Visual.DiffImage == "" {
			continue
		}
		diffPath := filepath.Join(outputDir, filepath.FromSlash(page.Visual.DiffImage))
		diffInfo, diffStatErr := os.Stat(diffPath)
		if diffStatErr != nil || !diffInfo.Mode().IsRegular() || diffInfo.Size() == 0 {
			return &CompareError{
				Code:    ErrorCodeCompareVerifyFailed,
				Message: fmt.Sprintf("diff image for page %d is missing or empty", page.Page),
				Details: map[string]any{"page": page.Page},
				Cause:   diffStatErr,
			}
		}
		file, openErr := os.Open(diffPath)
		if openErr != nil {
			return &CompareError{
				Code:    ErrorCodeCompareVerifyFailed,
				Message: fmt.Sprintf("diff image for page %d could not be read back", page.Page),
				Details: map[string]any{"page": page.Page},
				Cause:   openErr,
			}
		}
		config, decodeErr := png.DecodeConfig(file)
		_ = file.Close()
		if decodeErr != nil || config.Width <= 0 || config.Height <= 0 {
			return &CompareError{
				Code:    ErrorCodeCompareVerifyFailed,
				Message: fmt.Sprintf("diff image for page %d is not a valid PNG", page.Page),
				Details: map[string]any{"page": page.Page},
				Cause:   decodeErr,
			}
		}
	}

	return nil
}

// buildCompareTextDiff splits both page texts into lines and runs an LCS-based
// line diff. When ignoreWhitespace is set, runs of whitespace are collapsed and
// line ends trimmed only for comparison; the report keeps the original lines.
func buildCompareTextDiff(baseText, revisedText string, ignoreWhitespace bool) (TextDiff, []string) {
	baseLinesAll, baseTotal, baseLineTruncated, baseLineCapped := splitCompareTextLines(baseText)
	revisedLinesAll, revisedTotal, revisedLineTruncated, revisedLineCapped := splitCompareTextLines(revisedText)

	warnings := make([]string, 0, 3)
	if baseLineTruncated || revisedLineTruncated {
		warnings = append(warnings, fmt.Sprintf("Text exceeded %d lines; only the first %d lines were compared.", CompareMaxPageLines, CompareMaxPageLines))
	}
	if baseLineCapped || revisedLineCapped {
		warnings = append(warnings, fmt.Sprintf("Long text lines were truncated to %d characters.", CompareMaxLineRunes))
	}

	baseLines := baseLinesAll
	if baseLineTruncated {
		baseLines = baseLinesAll[:min(len(baseLinesAll), CompareMaxPageLines)]
	}
	revisedLines := revisedLinesAll
	if revisedLineTruncated {
		revisedLines = revisedLinesAll[:min(len(revisedLinesAll), CompareMaxPageLines)]
	}

	baseKeys := make([]string, len(baseLines))
	for index, line := range baseLines {
		baseKeys[index] = compareLineKey(line, ignoreWhitespace)
	}
	revisedKeys := make([]string, len(revisedLines))
	for index, line := range revisedLines {
		revisedKeys[index] = compareLineKey(line, ignoreWhitespace)
	}

	diff := TextDiff{
		BaseLines:    baseTotal,
		RevisedLines: revisedTotal,
		Hunks:        make([]TextHunk, 0),
		Truncated:    baseLineTruncated || revisedLineTruncated || baseLineCapped || revisedLineCapped,
	}

	n := len(baseLines)
	m := len(revisedLines)
	width := m + 1
	lcs := make([]uint16, (n+1)*width)
	at := func(i, j int) uint16 {
		return lcs[i*width+j]
	}
	for i := n - 1; i >= 0; i-- {
		for j := m - 1; j >= 0; j-- {
			if baseKeys[i] == revisedKeys[j] {
				lcs[i*width+j] = at(i+1, j+1) + 1
				continue
			}
			down := at(i+1, j)
			right := at(i, j+1)
			if down >= right {
				lcs[i*width+j] = down
			} else {
				lcs[i*width+j] = right
			}
		}
	}

	pendingBase := make([]string, 0, 4)
	pendingRevised := make([]string, 0, 4)
	pendingBaseStart := 0
	pendingRevisedStart := 0

	emitHunk := func() {
		if len(pendingBase) == 0 && len(pendingRevised) == 0 {
			return
		}
		hunk := TextHunk{
			BaseLines:    append([]string(nil), pendingBase...),
			RevisedLines: append([]string(nil), pendingRevised...),
		}
		switch {
		case len(pendingBase) > 0 && len(pendingRevised) > 0:
			hunk.Kind = "changed"
			hunk.BaseStart = pendingBaseStart
			hunk.BaseEnd = pendingBaseStart + len(pendingBase) - 1
			hunk.RevisedStart = pendingRevisedStart
			hunk.RevisedEnd = pendingRevisedStart + len(pendingRevised) - 1
			diff.ChangedLines += max(len(pendingBase), len(pendingRevised))
		case len(pendingBase) > 0:
			hunk.Kind = "removed"
			hunk.BaseStart = pendingBaseStart
			hunk.BaseEnd = pendingBaseStart + len(pendingBase) - 1
			diff.RemovedLines += len(pendingBase)
		default:
			hunk.Kind = "added"
			hunk.RevisedStart = pendingRevisedStart
			hunk.RevisedEnd = pendingRevisedStart + len(pendingRevised) - 1
			diff.AddedLines += len(pendingRevised)
		}

		diff.Changed = true
		if len(diff.Hunks) < CompareMaxHunks {
			diff.Hunks = append(diff.Hunks, hunk)
		} else {
			diff.Truncated = true
		}
		pendingBase = pendingBase[:0]
		pendingRevised = pendingRevised[:0]
		pendingBaseStart = 0
		pendingRevisedStart = 0
	}

	i, j := 0, 0
	for i < n || j < m {
		switch {
		case i < n && j < m && baseKeys[i] == revisedKeys[j]:
			emitHunk()
			i++
			j++
		case i < n && (j >= m || at(i+1, j) >= at(i, j+1)):
			if len(pendingBase) == 0 {
				pendingBaseStart = i + 1
			}
			if len(pendingRevised) == 0 && pendingRevisedStart == 0 {
				pendingRevisedStart = j + 1
			}
			pendingBase = append(pendingBase, baseLines[i])
			i++
		default:
			if len(pendingRevised) == 0 {
				pendingRevisedStart = j + 1
			}
			if len(pendingBase) == 0 && pendingBaseStart == 0 {
				pendingBaseStart = i + 1
			}
			pendingRevised = append(pendingRevised, revisedLines[j])
			j++
		}
	}
	emitHunk()

	if diff.Truncated && len(diff.Hunks) >= CompareMaxHunks {
		warnings = append(warnings, fmt.Sprintf("Only the first %d diff hunks are stored in the report.", CompareMaxHunks))
	}

	return diff, warnings
}

func splitCompareTextLines(text string) (lines []string, total int, lineTruncated bool, lineCapped bool) {
	normalized := strings.ReplaceAll(text, "\r\n", "\n")
	normalized = strings.ReplaceAll(normalized, "\r", "\n")
	normalized = strings.TrimRight(normalized, "\n\f")
	if normalized == "" {
		return nil, 0, false, false
	}
	all := strings.Split(normalized, "\n")
	total = len(all)
	if len(all) > CompareMaxPageLines {
		all = all[:CompareMaxPageLines]
		lineTruncated = true
	}
	lines = make([]string, len(all))
	for index, line := range all {
		capped, truncated := capCompareLine(line)
		lines[index] = capped
		if truncated {
			lineCapped = true
		}
	}

	return lines, total, lineTruncated, lineCapped
}

func capCompareLine(line string) (string, bool) {
	runes := []rune(line)
	if len(runes) <= CompareMaxLineRunes {
		return line, false
	}

	return string(runes[:CompareMaxLineRunes]), true
}

func compareLineKey(line string, ignoreWhitespace bool) string {
	if !ignoreWhitespace {
		return line
	}

	return strings.Join(strings.Fields(line), " ")
}
