package engine

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/IvanDec0/go-pdfgen/pdfedit"
)

// PDF stamp: page numbers, Bates numbering, text/image watermarks and image
// stamps. The editor applies one stamp per page in a single read/write pass,
// so per-page text is exact without an overlay document.
//
// Verification is structural: page count and dimensions must not change and
// the page content streams must differ. The tool never claims the text is
// present; proving that would require rasterising the page and running OCR.

const (
	StampModePageNumbers = "pageNumbers"
	StampModeBates       = "bates"
	StampModeWatermark   = "watermark"
	StampModeImageStamp  = "imageStamp"

	StampPlacementWatermark = "watermark"
	StampPlacementStamp     = "stamp"

	StampMinFontSize      = 4
	StampMaxFontSize      = 144
	StampMaxMargin        = 144.0
	StampMinStartNumber   = 1
	StampMaxStartNumber   = 1_000_000_000
	StampMinPadding       = 1
	StampMaxPadding       = 12
	StampMaxPageCount     = 2000
	StampMaxImageBytes    = 20 << 20
	StampMaxTextLength    = 200
	StampMaxAffixLength   = 64
	StampMaxSeparatorLen  = 8
	StampDefaultPadding   = 6
	StampDefaultSeparator = "-"
)

const (
	ErrorCodeStampFailed              = "PDF_STAMP_FAILED"
	ErrorCodeStampModeInvalid         = "PDF_STAMP_MODE_INVALID"
	ErrorCodeStampAnchorInvalid       = "PDF_STAMP_ANCHOR_INVALID"
	ErrorCodeStampFontSizeInvalid     = "PDF_STAMP_FONT_SIZE_INVALID"
	ErrorCodeStampOpacityInvalid      = "PDF_STAMP_OPACITY_INVALID"
	ErrorCodeStampColorInvalid        = "PDF_STAMP_COLOR_INVALID"
	ErrorCodeStampMarginInvalid       = "PDF_STAMP_MARGIN_INVALID"
	ErrorCodeStampPageSelectionBad    = "PDF_STAMP_PAGE_SELECTION_INVALID"
	ErrorCodeStampPageSelectionBounds = "PDF_STAMP_PAGE_SELECTION_OUT_OF_BOUNDS"
	ErrorCodeStampNumberInvalid       = "PDF_STAMP_NUMBER_INVALID"
	ErrorCodeStampPaddingInvalid      = "PDF_STAMP_PADDING_INVALID"
	ErrorCodeStampFormatInvalid       = "PDF_STAMP_FORMAT_INVALID"
	ErrorCodeStampTextRequired        = "PDF_STAMP_TEXT_REQUIRED"
	ErrorCodeStampImageRequired       = "PDF_STAMP_IMAGE_REQUIRED"
	ErrorCodeStampImageInvalid        = "PDF_STAMP_IMAGE_INVALID"
	ErrorCodeStampImageTooLarge       = "PDF_STAMP_IMAGE_TOO_LARGE"
	ErrorCodeStampPositionInvalid     = "PDF_STAMP_POSITION_INVALID"
	ErrorCodeStampRotationInvalid     = "PDF_STAMP_ROTATION_INVALID"
	ErrorCodeStampPageLimit           = "PDF_STAMP_PAGE_LIMIT"
	ErrorCodeStampVerifyFailed        = "PDF_STAMP_VERIFY_FAILED"
	ErrorCodeStampMissingResult       = "PDF_STAMP_EXECUTION_MISSING_RESULT"
)

// StampOptions is the validated option surface for one stamp request. The tool
// layer parses the job options into this struct and the planner validates it
// against the real page count before execution.
type StampOptions struct {
	Mode string

	PageSelection string
	Anchor        string
	FontSize      int
	Color         string
	Opacity       float64
	Margin        float64

	// pageNumbers
	TextFormat  string
	StartNumber int

	// bates
	Prefix    string
	Suffix    string
	Separator string
	Padding   int

	// watermark / imageStamp
	Text      string
	ImagePath string
	Rotation  float64
	Diagonal  bool
	Repeat    bool
	OnTop     bool

	// imageStamp normalized placement
	X     float64
	Y     float64
	Scale float64
}

// ValidateStampOptions checks the mode-independent option rules. Page-count
// dependent checks live in ValidateStampPageSelection.
func ValidateStampOptions(opts StampOptions) *PageOpError {
	switch opts.Mode {
	case StampModePageNumbers, StampModeBates, StampModeWatermark, StampModeImageStamp:
	default:
		return &PageOpError{
			Code:    ErrorCodeStampModeInvalid,
			Message: "mode must be pageNumbers, bates, watermark or imageStamp",
		}
	}

	if !isValidStampAnchor(opts.Anchor) {
		return &PageOpError{
			Code:    ErrorCodeStampAnchorInvalid,
			Message: fmt.Sprintf("anchor must be one of tl, tc, tr, l, c, r, bl, bc, br; got %q", opts.Anchor),
		}
	}
	if opts.FontSize < StampMinFontSize || opts.FontSize > StampMaxFontSize {
		return &PageOpError{
			Code:    ErrorCodeStampFontSizeInvalid,
			Message: fmt.Sprintf("fontSize must be between %d and %d", StampMinFontSize, StampMaxFontSize),
			Details: map[string]any{"fontSize": opts.FontSize},
		}
	}
	if opts.Opacity < 0 || opts.Opacity > 1 || math.IsNaN(opts.Opacity) {
		return &PageOpError{
			Code:    ErrorCodeStampOpacityInvalid,
			Message: "opacity must be between 0 and 1",
			Details: map[string]any{"opacity": opts.Opacity},
		}
	}
	if !isValidStampColor(opts.Color) {
		return &PageOpError{
			Code:    ErrorCodeStampColorInvalid,
			Message: fmt.Sprintf("color must be a hex value such as #000000; got %q", opts.Color),
		}
	}
	if opts.Margin < 0 || opts.Margin > StampMaxMargin {
		return &PageOpError{
			Code:    ErrorCodeStampMarginInvalid,
			Message: fmt.Sprintf("margin must be between 0 and %.0f points", StampMaxMargin),
			Details: map[string]any{"margin": opts.Margin},
		}
	}

	if opts.ImagePath != "" {
		if err := validateStampImage(opts.ImagePath); err != nil {
			return err
		}
	}

	switch opts.Mode {
	case StampModePageNumbers:
		if err := validateStampFormat(opts.TextFormat); err != nil {
			return err
		}
		if err := validateStampNumber(opts.StartNumber); err != nil {
			return err
		}
	case StampModeBates:
		if err := validateStampNumber(opts.StartNumber); err != nil {
			return err
		}
		if opts.Padding < StampMinPadding || opts.Padding > StampMaxPadding {
			return &PageOpError{
				Code:    ErrorCodeStampPaddingInvalid,
				Message: fmt.Sprintf("padding must be between %d and %d digits", StampMinPadding, StampMaxPadding),
				Details: map[string]any{"padding": opts.Padding},
			}
		}
		if len(opts.Prefix) > StampMaxAffixLength || len(opts.Suffix) > StampMaxAffixLength {
			return &PageOpError{
				Code:    ErrorCodeStampFormatInvalid,
				Message: fmt.Sprintf("prefix and suffix must be at most %d characters", StampMaxAffixLength),
			}
		}
		if len(opts.Separator) > StampMaxSeparatorLen {
			return &PageOpError{
				Code:    ErrorCodeStampFormatInvalid,
				Message: fmt.Sprintf("separator must be at most %d characters", StampMaxSeparatorLen),
			}
		}
	case StampModeWatermark:
		if opts.ImagePath == "" {
			if strings.TrimSpace(opts.Text) == "" {
				return &PageOpError{Code: ErrorCodeStampTextRequired, Message: "text is required for a text watermark"}
			}
			if len(opts.Text) > StampMaxTextLength {
				return &PageOpError{
					Code:    ErrorCodeStampFormatInvalid,
					Message: fmt.Sprintf("text must be at most %d characters", StampMaxTextLength),
				}
			}
			if err := validateStampRotation(opts.Rotation); err != nil {
				return err
			}
		}
		if opts.ImagePath != "" && strings.TrimSpace(opts.Text) != "" {
			return &PageOpError{
				Code:    ErrorCodeStampImageInvalid,
				Message: "choose either text or an image for the watermark, not both",
			}
		}
		if opts.ImagePath != "" && opts.Repeat {
			return &PageOpError{
				Code:    ErrorCodeStampImageInvalid,
				Message: "repeated watermarks are text only",
			}
		}
	case StampModeImageStamp:
		if strings.TrimSpace(opts.ImagePath) == "" {
			return &PageOpError{Code: ErrorCodeStampImageRequired, Message: "imagePath is required for an image stamp"}
		}
		if opts.X < 0 || opts.X > 1 || opts.Y < 0 || opts.Y > 1 || math.IsNaN(opts.X) || math.IsNaN(opts.Y) {
			return &PageOpError{
				Code:    ErrorCodeStampPositionInvalid,
				Message: "x and y must be between 0 and 1 (normalized page position)",
			}
		}
		if opts.Scale <= 0 || opts.Scale > 1 || math.IsNaN(opts.Scale) {
			return &PageOpError{
				Code:    ErrorCodeStampPositionInvalid,
				Message: "scale must be greater than 0 and at most 1 (fraction of the page width)",
			}
		}
	}

	return nil
}

func validateStampFormat(format string) *PageOpError {
	if format == "" {
		return &PageOpError{Code: ErrorCodeStampFormatInvalid, Message: "textFormat is required"}
	}
	if len(format) > StampMaxTextLength {
		return &PageOpError{
			Code:    ErrorCodeStampFormatInvalid,
			Message: fmt.Sprintf("textFormat must be at most %d characters", StampMaxTextLength),
		}
	}
	// Only the two documented placeholders expand; anything else is literal
	// text, which lets a user print a fixed label on every selected page.
	remainder := strings.ReplaceAll(format, "%p", "")
	remainder = strings.ReplaceAll(remainder, "%P", "")
	if strings.Contains(remainder, "%") {
		return &PageOpError{
			Code:    ErrorCodeStampFormatInvalid,
			Message: "textFormat supports %p (page number) and %P (page count); remove the other percent tokens",
		}
	}

	return nil
}

func validateStampNumber(number int) *PageOpError {
	if number < StampMinStartNumber || number > StampMaxStartNumber {
		return &PageOpError{
			Code:    ErrorCodeStampNumberInvalid,
			Message: fmt.Sprintf("startNumber must be between %d and %d", StampMinStartNumber, StampMaxStartNumber),
			Details: map[string]any{"startNumber": number},
		}
	}

	return nil
}

func validateStampRotation(rotation float64) *PageOpError {
	if rotation < -180 || rotation > 180 || math.IsNaN(rotation) {
		return &PageOpError{
			Code:    ErrorCodeStampRotationInvalid,
			Message: "rotation must be between -180 and 180 degrees",
			Details: map[string]any{"rotation": rotation},
		}
	}

	return nil
}

func validateStampImage(path string) *PageOpError {
	info, err := os.Stat(path)
	if err != nil {
		if os.IsNotExist(err) {
			return &PageOpError{Code: ErrorCodeStampImageInvalid, Message: fmt.Sprintf("stamp image was not found: %s", filepath.Base(path))}
		}
		return &PageOpError{Code: ErrorCodeStampImageInvalid, Message: fmt.Sprintf("stamp image is not accessible: %s", filepath.Base(path)), Cause: err}
	}
	if info.IsDir() {
		return &PageOpError{Code: ErrorCodeStampImageInvalid, Message: fmt.Sprintf("stamp image is a folder: %s", filepath.Base(path))}
	}
	if info.Size() > StampMaxImageBytes {
		return &PageOpError{
			Code:    ErrorCodeStampImageTooLarge,
			Message: fmt.Sprintf("stamp image must be at most %d MB", StampMaxImageBytes>>20),
			Details: map[string]any{"sizeBytes": info.Size(), "limitBytes": StampMaxImageBytes},
		}
	}
	switch strings.ToLower(filepath.Ext(path)) {
	case ".png", ".jpg", ".jpeg":
		return nil
	default:
		return &PageOpError{
			Code:    ErrorCodeStampImageInvalid,
			Message: "stamp image must be a PNG or JPEG file",
		}
	}
}

// ValidateStampPageSelection validates the selection against a known page
// count. A non-positive pageCount defers the bounds check to execution.
func ValidateStampPageSelection(pageSelection string, pageCount int) *PageOpError {
	if pageCount < 1 {
		return nil
	}

	_, _, selectionErr := resolvePageSelection(pageSelection, pageCount, ErrorCodeStampPageSelectionBad)
	if selectionErr != nil {
		return selectionErr
	}

	return nil
}

// Stamp applies one stamp request and returns the number of stamped pages so a
// Bates sequence can continue in the next input. firstNumber is the number for
// the first selected page in Bates mode; pageNumbers uses opts.StartNumber.
func Stamp(ctx context.Context, inputPath, outputPath string, opts StampOptions, firstNumber int) (int, *PageOpError) {
	if err := ctx.Err(); err != nil {
		return 0, pageOpCanceled("stamp canceled", err)
	}

	if optionErr := ValidateStampOptions(opts); optionErr != nil {
		return 0, optionErr
	}

	pageCount, countErr := PageOpPageCount(inputPath)
	if countErr != nil {
		return 0, countErr
	}
	if pageCount > StampMaxPageCount {
		return 0, &PageOpError{
			Code:    ErrorCodeStampPageLimit,
			Message: fmt.Sprintf("%s has %d pages; stamping is limited to %d pages", filepath.Base(inputPath), pageCount, StampMaxPageCount),
			Details: map[string]any{"pageCount": pageCount, "limit": StampMaxPageCount},
		}
	}

	if selectionErr := ValidateStampPageSelection(opts.PageSelection, pageCount); selectionErr != nil {
		return 0, selectionErr
	}

	pages, pageErr := stampSelectedPages(opts.PageSelection, pageCount)
	if pageErr != nil {
		return 0, pageErr
	}

	if outputErr := validatePageOpFileOutput(inputPath, outputPath); outputErr != nil {
		return 0, outputErr
	}

	inputDigest, digestErr := pdfContentDigest(ctx, inputPath)
	if digestErr != nil {
		return 0, mapStampInputReadError(inputPath, digestErr)
	}

	if err := applyStamp(ctx, inputPath, outputPath, opts, firstNumber, pages, pageCount); err != nil {
		return 0, err
	}

	outputDigest, digestErr := pdfContentDigest(ctx, outputPath)
	if digestErr != nil {
		_ = os.Remove(outputPath)
		return 0, &PageOpError{
			Code:    ErrorCodeStampVerifyFailed,
			Message: fmt.Sprintf("the stamped content stream could not be read back: %s", filepath.Base(outputPath)),
			Cause:   digestErr,
		}
	}
	if outputDigest == inputDigest {
		_ = os.Remove(outputPath)
		return 0, &PageOpError{
			Code:    ErrorCodeStampVerifyFailed,
			Message: "the stamped PDF content stream did not change",
		}
	}
	if verifyErr := verifyStampGeometry(ctx, inputPath, outputPath, pageCount); verifyErr != nil {
		_ = os.Remove(outputPath)
		return 0, verifyErr
	}

	return len(pages), nil
}

func applyStamp(ctx context.Context, inputPath, outputPath string, opts StampOptions, firstNumber int, pages []int, pageCount int) *PageOpError {
	if ctx != nil {
		if err := ctx.Err(); err != nil {
			return pageOpCanceled("stamp canceled", err)
		}
	}
	doc, openErr := pdfedit.OpenFile(inputPath)
	if openErr != nil {
		return mapStampInputReadError(inputPath, openErr)
	}
	var imageData []byte
	if opts.ImagePath != "" {
		data, readErr := os.ReadFile(opts.ImagePath)
		if readErr != nil {
			return &PageOpError{Code: ErrorCodeStampImageInvalid, Message: fmt.Sprintf("stamp image could not be read: %s", filepath.Base(opts.ImagePath)), Cause: readErr}
		}
		imageData = data
	}
	stampOpts := pdfedit.StampOptions{
		Mode:          opts.Mode,
		PageSelection: opts.PageSelection,
		Anchor:        opts.Anchor,
		FontSize:      float64(opts.FontSize),
		Color:         opts.Color,
		Opacity:       opts.Opacity,
		Margin:        opts.Margin,
		TextFormat:    opts.TextFormat,
		StartNumber:   opts.StartNumber,
		Prefix:        opts.Prefix,
		Suffix:        opts.Suffix,
		Separator:     opts.Separator,
		Padding:       opts.Padding,
		Text:          opts.Text,
		ImageData:     imageData,
		Rotation:      opts.Rotation,
		Diagonal:      opts.Diagonal,
		Repeat:        opts.Repeat,
		OnTop:         opts.OnTop,
		X:             opts.X,
		Y:             opts.Y,
		Scale:         opts.Scale,
	}
	if _, stampErr := doc.Stamp(stampOpts, firstNumber); stampErr != nil {
		return mapStampExecutionError(inputPath, stampErr)
	}
	if saveErr := doc.Save(outputPath, pdfedit.SaveOptions{}); saveErr != nil {
		return mapStampExecutionError(inputPath, saveErr)
	}
	return nil
}

func mapStampInputReadError(inputPath string, err error) *PageOpError {
	message := strings.ToLower(err.Error())
	if strings.Contains(message, "password") || strings.Contains(message, "encrypt") || strings.Contains(message, "protected") {
		return &PageOpError{
			Code:    ErrorCodeProtectedInputPDF,
			Message: fmt.Sprintf("%s is password-protected; unlock it and try again", filepath.Base(inputPath)),
			Cause:   err,
		}
	}

	return &PageOpError{
		Code:    ErrorCodeStampVerifyFailed,
		Message: fmt.Sprintf("the input content stream could not be read: %s", filepath.Base(inputPath)),
		Cause:   err,
	}
}

func mapStampExecutionError(inputPath string, err error) *PageOpError {
	message := strings.ToLower(err.Error())
	if strings.Contains(message, "password") || strings.Contains(message, "encrypt") || strings.Contains(message, "protected") {
		return &PageOpError{
			Code:    ErrorCodeProtectedInputPDF,
			Message: fmt.Sprintf("%s is password-protected; unlock it and try again", filepath.Base(inputPath)),
			Cause:   err,
		}
	}

	return &PageOpError{
		Code:    ErrorCodeStampFailed,
		Message: fmt.Sprintf("failed to stamp %s", filepath.Base(inputPath)),
		Cause:   err,
	}
}

func stampSelectedPages(pageSelection string, pageCount int) ([]int, *PageOpError) {
	_, ranges, selectionErr := resolvePageSelection(pageSelection, pageCount, ErrorCodeStampPageSelectionBad)
	if selectionErr != nil {
		return nil, selectionErr
	}

	if len(ranges) == 0 {
		pages := make([]int, 0, pageCount)
		for page := 1; page <= pageCount; page++ {
			pages = append(pages, page)
		}
		return pages, nil
	}

	pages := make([]int, 0, pageCount)
	for _, r := range ranges {
		for page := r.Start; page <= r.End; page++ {
			pages = append(pages, page)
		}
	}

	return pages, nil
}

func stampPageNumberText(format string, number, pageCount int) string {
	text := strings.ReplaceAll(format, "%p", strconv.Itoa(number))
	return strings.ReplaceAll(text, "%P", strconv.Itoa(pageCount))
}

func stampBatesText(opts StampOptions, number int) string {
	padded := strconv.Itoa(number)
	if len(padded) < opts.Padding {
		padded = strings.Repeat("0", opts.Padding-len(padded)) + padded
	}

	var builder strings.Builder
	if opts.Prefix != "" {
		builder.WriteString(opts.Prefix)
		builder.WriteString(opts.Separator)
	}
	builder.WriteString(padded)
	if opts.Suffix != "" {
		builder.WriteString(opts.Separator)
		builder.WriteString(opts.Suffix)
	}

	return builder.String()
}

func verifyStampGeometry(ctx context.Context, inputPath, outputPath string, wantPages int) *PageOpError {
	outDoc, err := pdfedit.OpenFile(outputPath)
	if err != nil {
		return &PageOpError{Code: ErrorCodeStampVerifyFailed, Message: fmt.Sprintf("the output PDF could not be read back: %s", filepath.Base(outputPath)), Cause: err}
	}
	if outDoc.PageCount() != wantPages {
		return &PageOpError{
			Code:    ErrorCodeStampVerifyFailed,
			Message: fmt.Sprintf("the output has %d page(s); expected %d", outDoc.PageCount(), wantPages),
			Details: map[string]any{"expected": wantPages, "actual": outDoc.PageCount()},
		}
	}
	inDoc, inputErr := pdfedit.OpenFile(inputPath)
	if inputErr != nil {
		return &PageOpError{Code: ErrorCodeStampVerifyFailed, Message: "the input page dimensions could not be read back", Cause: inputErr}
	}
	inputDims := inDoc.PageInfos()
	outputDims := outDoc.PageInfos()
	if len(inputDims) != len(outputDims) {
		return &PageOpError{Code: ErrorCodeStampVerifyFailed, Message: "the output page count changed"}
	}
	for index := range inputDims {
		if math.Abs(inputDims[index].Width-outputDims[index].Width) > 0.01 ||
			math.Abs(inputDims[index].Height-outputDims[index].Height) > 0.01 {
			return &PageOpError{
				Code: ErrorCodeStampVerifyFailed,
				Message: fmt.Sprintf("page %d changed size (%0.1fx%0.1f to %0.1fx%0.1f)", index+1,
					inputDims[index].Width, inputDims[index].Height, outputDims[index].Width, outputDims[index].Height),
				Details: map[string]any{"page": index + 1},
			}
		}
	}

	return nil
}

// pdfContentDigest hashes the decoded page content streams. It produces the
// structural change proof the stamp verification reports: page count and
// dimensions stay fixed, content changes.
func pdfContentDigest(ctx context.Context, path string) (string, error) {
	if ctx != nil {
		if err := ctx.Err(); err != nil {
			return "", err
		}
	}
	doc, err := pdfedit.OpenFile(path)
	if err != nil {
		return "", err
	}
	hash := sha256.New()
	for page := 1; page <= doc.PageCount(); page++ {
		data, contentErr := doc.PageContent(page)
		if contentErr != nil {
			return "", contentErr
		}
		_, _ = fmt.Fprintf(hash, "%d:%d:", page, len(data))
		_, _ = hash.Write(data)
	}
	if doc.PageCount() == 0 {
		return "", fmt.Errorf("no content streams were extracted")
	}
	return hex.EncodeToString(hash.Sum(nil)), nil
}

func isValidStampAnchor(value string) bool {
	normalized := strings.ToLower(strings.TrimSpace(value))
	normalized = strings.ReplaceAll(normalized, "-", "")
	normalized = strings.ReplaceAll(normalized, "_", "")
	switch normalized {
	case "tl", "topleft", "tc", "topcenter", "tr", "topright",
		"l", "left", "c", "center", "r", "right",
		"bl", "bottomleft", "bc", "bottomcenter", "br", "bottomright":
		return true
	default:
		return false
	}
}

func isValidStampColor(value string) bool {
	if !strings.HasPrefix(value, "#") {
		return false
	}
	hexPart := value[1:]
	if len(hexPart) != 3 && len(hexPart) != 6 {
		return false
	}
	for i := 0; i < len(hexPart); i++ {
		c := hexPart[i]
		if !((c >= '0' && c <= '9') || (c >= 'a' && c <= 'f') || (c >= 'A' && c <= 'F')) {
			return false
		}
	}
	return true
}
