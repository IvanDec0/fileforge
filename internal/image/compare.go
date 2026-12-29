package image

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"image/png"
	"math"
	"os"
	"path/filepath"
	"strings"

	"github.com/IvanDec0/go-vips/vips"
)

// Image comparison compares two same-size images with go-vips and writes a
// deterministic report plus a red-on-white diff image when pixels exceed the
// configured threshold.
//
// Policy decisions the report and the tool contract state explicitly:
//   - The base (first) and revised (second) inputs are identified by base file
//     name only; the report never leaks absolute paths or timestamps.
//   - A dimension mismatch is not a failure: the report records sizeMismatch,
//     both image dimensions and no metrics or diff image.
//   - A diff PNG is written only when at least one pixel differs by more than
//     the threshold; identical images (or differences within the threshold)
//     carry an empty diffImage field and no file.
//   - The diff PNG uses an opaque white background with changed pixels
//     highlighted in red, matching go-vips' Compare defaults.

const (
	ImageCompareDefaultThreshold = 24
	ImageCompareMinThreshold     = 0
	ImageCompareMaxThreshold     = 255
	ImageCompareReportSchema     = 1
	ImageCompareReportFile       = "report.json"
	ImageCompareDiffFile         = "diff.png"
)

const (
	ErrorCodeImageCompareInputCount        = "IMAGE_COMPARE_INPUT_COUNT"
	ErrorCodeImageCompareInputInvalid      = "IMAGE_COMPARE_INPUT_INVALID"
	ErrorCodeImageCompareInputUnsupported  = "IMAGE_COMPARE_INPUT_UNSUPPORTED"
	ErrorCodeImageCompareThresholdInvalid  = "IMAGE_COMPARE_THRESHOLD_INVALID"
	ErrorCodeImageCompareOptionInvalid     = "IMAGE_COMPARE_OPTION_INVALID"
	ErrorCodeImageCompareOutputDirInvalid  = "IMAGE_COMPARE_OUTPUT_DIR_INVALID"
	ErrorCodeImageCompareOutputExists      = "IMAGE_COMPARE_OUTPUT_EXISTS"
	ErrorCodeImageCompareFailed            = "IMAGE_COMPARE_FAILED"
	ErrorCodeImageCompareOutputWriteFailed = "IMAGE_COMPARE_OUTPUT_WRITE_FAILED"
	ErrorCodeImageComparePublishFailed     = "IMAGE_COMPARE_PUBLISH_FAILED"
	ErrorCodeImageCompareVerifyFailed      = "IMAGE_COMPARE_VERIFY_FAILED"
	ErrorCodeImageCompareExecutionMissing  = "IMAGE_COMPARE_EXECUTION_MISSING_RESULT"
)

// ImageCompareError is a typed compare failure with a stable detail code the
// tool layer maps to a canonical JobError.
type ImageCompareError struct {
	Code    string
	Message string
	Details map[string]any
	Cause   error
}

func (e *ImageCompareError) Error() string {
	if e == nil {
		return ""
	}
	if e.Cause == nil {
		return e.Message
	}

	return fmt.Sprintf("%s: %v", e.Message, e.Cause)
}

func (e *ImageCompareError) Unwrap() error {
	if e == nil {
		return nil
	}

	return e.Cause
}

// ImageCompareOptions is one validated comparison request. Threshold 0 is an
// explicit exact-pixel comparison; callers that want the UI default use
// ImageCompareDefaultThreshold.
type ImageCompareOptions struct {
	Threshold int
}

// NormalizeImageCompareOptions rejects values outside the supported bounds.
func NormalizeImageCompareOptions(options ImageCompareOptions) (ImageCompareOptions, *ImageCompareError) {
	if options.Threshold < ImageCompareMinThreshold || options.Threshold > ImageCompareMaxThreshold {
		return ImageCompareOptions{}, &ImageCompareError{
			Code:    ErrorCodeImageCompareThresholdInvalid,
			Message: fmt.Sprintf("threshold must be between %d and %d", ImageCompareMinThreshold, ImageCompareMaxThreshold),
			Details: map[string]any{"threshold": options.Threshold},
		}
	}

	return ImageCompareOptions{Threshold: options.Threshold}, nil
}

// ImageCompareInput identifies one comparison input by base file name and
// pixel dimensions. It is used both by inspection and by the report schema.
type ImageCompareInput struct {
	Name   string `json:"name"`
	Width  int    `json:"width"`
	Height int    `json:"height"`
}

// ImageCompareBounds is the inclusive pixel rectangle of changed pixels. X and
// Y start at the top-left of the compared image.
type ImageCompareBounds struct {
	X      int `json:"x"`
	Y      int `json:"y"`
	Width  int `json:"width"`
	Height int `json:"height"`
}

// ImageCompareMetrics is the go-vips comparison result serialized in the
// report. PSNR is nil when the images are pixel-identical (PSNR is +Inf),
// because JSON has no infinity value.
type ImageCompareMetrics struct {
	MAE        float64             `json:"mae"`
	RMSE       float64             `json:"rmse"`
	PSNR       *float64            `json:"psnr"`
	SSIM       float64             `json:"ssim"`
	DiffPixels int                 `json:"diffPixels"`
	DiffRatio  float64             `json:"diffRatio"`
	DiffBounds *ImageCompareBounds `json:"diffBounds"`
}

// ImageCompareReport is the report.json schema. Ordering is deterministic:
// fixed struct field order, base/revised names only and no timestamps or
// absolute paths.
type ImageCompareReport struct {
	SchemaVersion int                  `json:"schemaVersion"`
	Base          ImageCompareInput    `json:"base"`
	Revised       ImageCompareInput    `json:"revised"`
	Threshold     int                  `json:"threshold"`
	SizeMismatch  bool                 `json:"sizeMismatch"`
	Metrics       *ImageCompareMetrics `json:"metrics"`
	DiffImage     string               `json:"diffImage"`
	Warnings      []string             `json:"warnings"`
}

// ImageCompareRequest names the two images and the directory the report and
// optional diff image are written into. The tool stages a fresh directory and
// publishes it atomically after CompareImages returns.
type ImageCompareRequest struct {
	BasePath    string
	RevisedPath string
	OutputDir   string
}

// ImageCompareOutput is what CompareImages produced. DiffFiles are relative to
// OutputDir and use forward slashes.
type ImageCompareOutput struct {
	Report     ImageCompareReport
	ReportPath string
	DiffFiles  []string
}

// InspectImageCompareInput validates one input without comparing pixels. It
// checks the extension, reads the file and asks go-vips for its dimensions.
func InspectImageCompareInput(inputPath string) (ImageCompareInput, *ImageCompareError) {
	_, info, compareErr := readImageCompareInput(inputPath)
	return info, compareErr
}

func readImageCompareInput(inputPath string) ([]byte, ImageCompareInput, *ImageCompareError) {
	trimmed := strings.TrimSpace(inputPath)
	if trimmed == "" {
		return nil, ImageCompareInput{}, &ImageCompareError{
			Code:    ErrorCodeImageCompareInputInvalid,
			Message: "inputPath is required",
		}
	}

	info, statErr := os.Stat(trimmed)
	if statErr != nil {
		name := filepath.Base(trimmed)
		if errors.Is(statErr, os.ErrNotExist) {
			return nil, ImageCompareInput{}, &ImageCompareError{
				Code:    ErrorCodeImageCompareInputInvalid,
				Message: fmt.Sprintf("input image was not found: %s", name),
				Cause:   statErr,
			}
		}
		return nil, ImageCompareInput{}, &ImageCompareError{
			Code:    ErrorCodeImageCompareInputInvalid,
			Message: fmt.Sprintf("input image is not accessible: %s", name),
			Cause:   statErr,
		}
	}
	if info.IsDir() {
		return nil, ImageCompareInput{}, &ImageCompareError{
			Code:    ErrorCodeImageCompareInputInvalid,
			Message: fmt.Sprintf("input path is a directory: %s", filepath.Base(trimmed)),
		}
	}

	extension := strings.ToLower(strings.TrimPrefix(filepath.Ext(trimmed), "."))
	if !isSupportedCompareExtension(extension) {
		return nil, ImageCompareInput{}, &ImageCompareError{
			Code: ErrorCodeImageCompareInputUnsupported,
			Message: fmt.Sprintf(
				"%s is not a supported image. Use %s.",
				filepath.Base(trimmed),
				strings.Join(imageInputExtensions, ", "),
			),
			Details: map[string]any{"inputPath": trimmed, "extension": extension},
		}
	}

	data, readErr := os.ReadFile(trimmed)
	if readErr != nil {
		return nil, ImageCompareInput{}, &ImageCompareError{
			Code:    ErrorCodeImageCompareInputInvalid,
			Message: fmt.Sprintf("input image could not be read: %s", filepath.Base(trimmed)),
			Cause:   readErr,
		}
	}

	size, sizeErr := vips.ReadSize(data)
	if sizeErr != nil || size.Width < 1 || size.Height < 1 {
		return nil, ImageCompareInput{}, &ImageCompareError{
			Code: ErrorCodeImageCompareInputInvalid,
			Message: fmt.Sprintf(
				"input image could not be decoded: %s",
				filepath.Base(trimmed),
			),
			Details: map[string]any{"inputPath": trimmed, "reason": boundedImageCompareReason(sizeErr)},
			Cause:   sizeErr,
		}
	}

	return data, ImageCompareInput{
		Name:   filepath.Base(trimmed),
		Width:  size.Width,
		Height: size.Height,
	}, nil
}

func isSupportedCompareExtension(extension string) bool {
	for _, supported := range imageInputExtensions {
		if extension == supported {
			return true
		}
	}

	return false
}

// CompareImages compares req.BasePath (original) against req.RevisedPath
// (revised) and writes report.json plus diff.png (when pixels differ) into
// req.OutputDir. A dimension mismatch produces a valid report with
// sizeMismatch set instead of an error.
func CompareImages(ctx context.Context, req ImageCompareRequest, options ImageCompareOptions) (ImageCompareOutput, *ImageCompareError) {
	if ctx == nil {
		ctx = context.Background()
	}
	if ctxErr := ctx.Err(); ctxErr != nil {
		return ImageCompareOutput{}, &ImageCompareError{Code: "CANCELED", Message: "compare canceled", Cause: ctxErr}
	}

	normalized, optionErr := NormalizeImageCompareOptions(options)
	if optionErr != nil {
		return ImageCompareOutput{}, optionErr
	}

	basePath := strings.TrimSpace(req.BasePath)
	revisedPath := strings.TrimSpace(req.RevisedPath)
	outputDir := strings.TrimSpace(req.OutputDir)
	if basePath == "" || revisedPath == "" {
		return ImageCompareOutput{}, &ImageCompareError{
			Code:    ErrorCodeImageCompareInputCount,
			Message: "two image inputs are required: base first, revised second",
		}
	}
	if outputDir == "" {
		return ImageCompareOutput{}, &ImageCompareError{
			Code:    ErrorCodeImageCompareOptionInvalid,
			Message: "outputDir is required",
		}
	}

	baseData, baseInfo, baseErr := readImageCompareInput(basePath)
	if baseErr != nil {
		return ImageCompareOutput{}, baseErr
	}
	revisedData, revisedInfo, revisedErr := readImageCompareInput(revisedPath)
	if revisedErr != nil {
		return ImageCompareOutput{}, revisedErr
	}

	if mkdirErr := os.MkdirAll(outputDir, 0o755); mkdirErr != nil {
		return ImageCompareOutput{}, &ImageCompareError{
			Code:    ErrorCodeImageCompareOutputWriteFailed,
			Message: "could not prepare the compare output folder",
			Cause:   mkdirErr,
		}
	}

	report := ImageCompareReport{
		SchemaVersion: ImageCompareReportSchema,
		Base:          baseInfo,
		Revised:       revisedInfo,
		Threshold:     normalized.Threshold,
		Warnings:      make([]string, 0),
	}

	diffBackground := vips.ColorWhite
	result, compareErr := vips.Compare(baseData, revisedData, vips.CompareOptions{
		Threshold:      normalized.Threshold,
		ComputeDiff:    true,
		DiffBackground: &diffBackground,
	})
	if compareErr != nil {
		if ctxErr := ctx.Err(); ctxErr != nil {
			return ImageCompareOutput{}, &ImageCompareError{Code: "CANCELED", Message: "compare canceled", Cause: ctxErr}
		}
		if errors.Is(compareErr, vips.ErrCompareSizeMismatch) {
			report.SizeMismatch = true
			report.Warnings = append(report.Warnings, fmt.Sprintf(
				"Image sizes differ (%dx%d vs %dx%d); pixel comparison was skipped.",
				baseInfo.Width, baseInfo.Height, revisedInfo.Width, revisedInfo.Height,
			))
			return writeVerifiedImageCompareOutput(outputDir, report, nil)
		}
		return ImageCompareOutput{}, &ImageCompareError{
			Code:    ErrorCodeImageCompareFailed,
			Message: "images could not be compared",
			Details: map[string]any{"reason": boundedImageCompareReason(compareErr)},
			Cause:   compareErr,
		}
	}
	if result.Diff != nil {
		defer func() {
			_ = result.Diff.Close()
		}()
	}

	metrics := &ImageCompareMetrics{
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
		metrics.DiffBounds = &ImageCompareBounds{
			X:      bounds.Min.X,
			Y:      bounds.Min.Y,
			Width:  bounds.Dx(),
			Height: bounds.Dy(),
		}
	}
	report.Metrics = metrics

	diffFiles := make([]string, 0, 1)
	if result.DiffPixels > 0 {
		if result.Diff == nil {
			return ImageCompareOutput{}, &ImageCompareError{
				Code:    ErrorCodeImageCompareFailed,
				Message: "the diff image was not produced",
			}
		}
		diffPath := filepath.Join(outputDir, ImageCompareDiffFile)
		if saveErr := result.Diff.SaveFile(diffPath, vips.Options{Type: vips.FormatPNG}); saveErr != nil {
			return ImageCompareOutput{}, &ImageCompareError{
				Code:    ErrorCodeImageCompareOutputWriteFailed,
				Message: "the diff image could not be written",
				Details: map[string]any{"reason": boundedImageCompareReason(saveErr)},
				Cause:   saveErr,
			}
		}
		report.DiffImage = ImageCompareDiffFile
		diffFiles = append(diffFiles, ImageCompareDiffFile)
	} else if result.MAE > 0 {
		report.Warnings = append(report.Warnings, "Images differ only within the threshold; no diff image was written.")
	}

	return writeVerifiedImageCompareOutput(outputDir, report, diffFiles)
}

func writeVerifiedImageCompareOutput(outputDir string, report ImageCompareReport, diffFiles []string) (ImageCompareOutput, *ImageCompareError) {
	reportPath, writeErr := writeImageCompareReport(outputDir, report)
	if writeErr != nil {
		return ImageCompareOutput{}, writeErr
	}
	if verifyErr := verifyImageCompareOutput(outputDir, report); verifyErr != nil {
		return ImageCompareOutput{}, verifyErr
	}

	return ImageCompareOutput{
		Report:     report,
		ReportPath: reportPath,
		DiffFiles:  diffFiles,
	}, nil
}

func writeImageCompareReport(outputDir string, report ImageCompareReport) (string, *ImageCompareError) {
	payload, marshalErr := json.MarshalIndent(report, "", "  ")
	if marshalErr != nil {
		return "", &ImageCompareError{
			Code:    ErrorCodeImageCompareOutputWriteFailed,
			Message: "compare report could not be encoded",
			Cause:   marshalErr,
		}
	}
	payload = append(payload, '\n')

	reportPath := filepath.Join(outputDir, ImageCompareReportFile)
	tempPath := reportPath + ".tmp"
	if writeErr := os.WriteFile(tempPath, payload, 0o644); writeErr != nil {
		return "", &ImageCompareError{
			Code:    ErrorCodeImageCompareOutputWriteFailed,
			Message: "compare report could not be written",
			Cause:   writeErr,
		}
	}
	if renameErr := os.Rename(tempPath, reportPath); renameErr != nil {
		_ = os.Remove(tempPath)
		return "", &ImageCompareError{
			Code:    ErrorCodeImageCompareOutputWriteFailed,
			Message: "compare report could not be moved into place",
			Cause:   renameErr,
		}
	}

	return reportPath, nil
}

// verifyImageCompareOutput proves the written report decodes, stays consistent
// and that every referenced diff image exists and decodes as a PNG of the
// compared dimensions before the tool publishes the folder.
func verifyImageCompareOutput(outputDir string, report ImageCompareReport) *ImageCompareError {
	reportPath := filepath.Join(outputDir, ImageCompareReportFile)
	info, statErr := os.Stat(reportPath)
	if statErr != nil || !info.Mode().IsRegular() || info.Size() == 0 {
		return &ImageCompareError{
			Code:    ErrorCodeImageCompareVerifyFailed,
			Message: "the compare report is missing or empty",
			Cause:   statErr,
		}
	}
	payload, readErr := os.ReadFile(reportPath)
	if readErr != nil {
		return &ImageCompareError{
			Code:    ErrorCodeImageCompareVerifyFailed,
			Message: "the compare report could not be read back",
			Cause:   readErr,
		}
	}
	var decoded ImageCompareReport
	if decodeErr := json.Unmarshal(payload, &decoded); decodeErr != nil {
		return &ImageCompareError{
			Code:    ErrorCodeImageCompareVerifyFailed,
			Message: "the compare report is not valid JSON",
			Cause:   decodeErr,
		}
	}
	if decoded.SchemaVersion != report.SchemaVersion || decoded.SizeMismatch != report.SizeMismatch {
		return &ImageCompareError{
			Code:    ErrorCodeImageCompareVerifyFailed,
			Message: "the compare report does not match the compared result",
		}
	}
	if decoded.SizeMismatch && decoded.Metrics != nil {
		return &ImageCompareError{
			Code:    ErrorCodeImageCompareVerifyFailed,
			Message: "the compare report mixes sizeMismatch and metrics",
		}
	}

	if report.DiffImage == "" {
		return nil
	}
	clean := filepath.Clean(filepath.FromSlash(report.DiffImage))
	if filepath.IsAbs(clean) || strings.HasPrefix(clean, "..") {
		return &ImageCompareError{
			Code:    ErrorCodeImageCompareVerifyFailed,
			Message: "the compare report references an unsafe diff image path",
		}
	}
	diffPath := filepath.Join(outputDir, clean)
	diffInfo, diffStatErr := os.Stat(diffPath)
	if diffStatErr != nil || !diffInfo.Mode().IsRegular() || diffInfo.Size() == 0 {
		return &ImageCompareError{
			Code:    ErrorCodeImageCompareVerifyFailed,
			Message: "the diff image is missing or empty",
			Cause:   diffStatErr,
		}
	}
	file, openErr := os.Open(diffPath)
	if openErr != nil {
		return &ImageCompareError{
			Code:    ErrorCodeImageCompareVerifyFailed,
			Message: "the diff image could not be read back",
			Cause:   openErr,
		}
	}
	config, decodeErr := png.DecodeConfig(file)
	_ = file.Close()
	if decodeErr != nil || config.Width <= 0 || config.Height <= 0 {
		return &ImageCompareError{
			Code:    ErrorCodeImageCompareVerifyFailed,
			Message: "the diff image is not a valid PNG",
			Cause:   decodeErr,
		}
	}
	if report.Metrics != nil && (config.Width != report.Base.Width || config.Height != report.Base.Height) {
		return &ImageCompareError{
			Code: ErrorCodeImageCompareVerifyFailed,
			Message: fmt.Sprintf(
				"the diff image is %dx%d; expected %dx%d",
				config.Width, config.Height, report.Base.Width, report.Base.Height,
			),
		}
	}

	return nil
}

func boundedImageCompareReason(err error) string {
	if err == nil {
		return ""
	}
	reason := strings.Join(strings.Fields(err.Error()), " ")
	if runes := []rune(reason); len(runes) > 200 {
		reason = string(runes[:200]) + "..."
	}

	return reason
}
