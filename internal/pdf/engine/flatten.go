package engine

import (
	"context"
	"fmt"
	"math"
	"os"
	"path/filepath"

	"github.com/IvanDec0/go-pdfgen/pdfedit"
)

// PDF flatten. Two honest operations:
//
//   - lock: marks every AcroForm field read-only. The fields stay interactive
//     containers; they just cannot be edited.
//   - annotations: draws annotation and widget appearances into the page
//     content and removes the annotation objects and the AcroForm. It is a
//     visual/print flatten: the marks become page content.
//
// both locks first, then performs the visual flatten. The final document has
// no interactive fields and no annotation objects.

const (
	FlattenModeLock        = "lock"
	FlattenModeAnnotations = "annotations"
	FlattenModeBoth        = "both"

	FlattenMethodLock            = "lock"
	FlattenMethodNative          = "native"
	FlattenMethodLockThenFlatten = "lock+native"
	FlattenMaxPageCount          = 2000
)

const (
	ErrorCodeFlattenModeInvalid        = "PDF_FLATTEN_MODE_INVALID"
	ErrorCodeFlattenPageLimit          = "PDF_FLATTEN_PAGE_LIMIT"
	ErrorCodeFlattenGhostscriptMissing = "PDF_FLATTEN_GHOSTSCRIPT_MISSING"
	ErrorCodeFlattenFailed             = "PDF_FLATTEN_FAILED"
	ErrorCodeFlattenVerifyFailed       = "PDF_FLATTEN_VERIFY_FAILED"
	ErrorCodeFlattenMissingResult      = "PDF_FLATTEN_EXECUTION_MISSING_RESULT"
)

// FlattenOptions is one validated flatten request.
type FlattenOptions struct {
	Mode string
}

// FlattenOutcome reports what the output actually contains.
type FlattenOutcome struct {
	PageCount            int
	AnnotationCount      int
	FieldCount           int
	Method               string
	Visual               bool
	ContentDigestChanged bool
}

// ValidateFlattenOptions checks the mode without touching a file.
func ValidateFlattenOptions(opts FlattenOptions) *PageOpError {
	switch opts.Mode {
	case FlattenModeLock, FlattenModeAnnotations, FlattenModeBoth:
		return nil
	default:
		return &PageOpError{
			Code:    ErrorCodeFlattenModeInvalid,
			Message: "mode must be lock, annotations or both",
		}
	}
}

// FlattenPDF writes the requested flattening of inputPath to outputPath.
func FlattenPDF(ctx context.Context, inputPath, outputPath string, opts FlattenOptions) (FlattenOutcome, *PageOpError) {
	outcome := FlattenOutcome{}
	if err := ctx.Err(); err != nil {
		return outcome, pageOpCanceled("flatten canceled", err)
	}
	if optionErr := ValidateFlattenOptions(opts); optionErr != nil {
		return outcome, optionErr
	}
	if outputErr := validatePageOpFileOutput(inputPath, outputPath); outputErr != nil {
		return outcome, outputErr
	}

	pageCount, countErr := PageOpPageCount(inputPath)
	if countErr != nil {
		return outcome, countErr
	}
	if pageCount > FlattenMaxPageCount {
		return outcome, &PageOpError{
			Code:    ErrorCodeFlattenPageLimit,
			Message: fmt.Sprintf("%s has %d pages; flatten is limited to %d pages", filepath.Base(inputPath), pageCount, FlattenMaxPageCount),
			Details: map[string]any{"pageCount": pageCount, "limit": FlattenMaxPageCount},
		}
	}

	if opts.Mode == FlattenModeLock {
		return flattenByLock(ctx, inputPath, outputPath, pageCount)
	}

	doc, openErr := pdfedit.OpenFile(inputPath)
	if openErr != nil {
		return outcome, &PageOpError{
			Code:    ErrorCodeFlattenFailed,
			Message: fmt.Sprintf("failed to open %s for flattening", filepath.Base(inputPath)),
			Cause:   openErr,
		}
	}
	if opts.Mode == FlattenModeBoth {
		if _, lockErr := doc.LockFormFields(); lockErr != nil {
			return outcome, &PageOpError{
				Code:    ErrorCodeFlattenFailed,
				Message: fmt.Sprintf("failed to lock the form fields of %s", filepath.Base(inputPath)),
				Cause:   lockErr,
			}
		}
	}
	if flattenErr := doc.FlattenForm(); flattenErr != nil {
		return outcome, &PageOpError{
			Code:    ErrorCodeFlattenFailed,
			Message: fmt.Sprintf("failed to flatten the form widgets of %s", filepath.Base(inputPath)),
			Cause:   flattenErr,
		}
	}
	if flattenErr := doc.FlattenAnnotations(); flattenErr != nil {
		return outcome, &PageOpError{
			Code:    ErrorCodeFlattenFailed,
			Message: fmt.Sprintf("failed to flatten the annotations of %s", filepath.Base(inputPath)),
			Cause:   flattenErr,
		}
	}
	if saveErr := doc.Save(outputPath, pdfedit.SaveOptions{}); saveErr != nil {
		_ = os.Remove(outputPath)
		return outcome, &PageOpError{
			Code:    ErrorCodeFlattenFailed,
			Message: fmt.Sprintf("failed to flatten %s", filepath.Base(inputPath)),
			Cause:   saveErr,
		}
	}

	verified, verifyErr := verifyFlattenOutput(ctx, inputPath, outputPath, pageCount, true)
	if verifyErr != nil {
		_ = os.Remove(outputPath)
		return outcome, verifyErr
	}

	outcome = verified.FlattenOutcome
	if opts.Mode == FlattenModeBoth {
		outcome.Method = FlattenMethodLockThenFlatten
	} else {
		outcome.Method = FlattenMethodNative
	}
	outcome.Visual = true

	return outcome, nil
}

func flattenByLock(ctx context.Context, inputPath, outputPath string, pageCount int) (FlattenOutcome, *PageOpError) {
	outcome := FlattenOutcome{}

	fields, listErr := ListFormFields(ctx, inputPath)
	if listErr != nil {
		return outcome, listErr
	}
	if _, lockErr := LockFormFields(ctx, inputPath, outputPath); lockErr != nil {
		return outcome, lockErr
	}

	verified, verifyErr := verifyFlattenOutput(ctx, inputPath, outputPath, pageCount, false)
	if verifyErr != nil {
		_ = os.Remove(outputPath)
		return outcome, verifyErr
	}
	for _, field := range verified.Fields {
		if !field.ReadOnly {
			_ = os.Remove(outputPath)
			return outcome, &PageOpError{
				Code:    ErrorCodeFlattenVerifyFailed,
				Message: fmt.Sprintf("field %q is still editable after the lock pass", field.Name),
			}
		}
	}

	outcome = verified.FlattenOutcome
	outcome.Method = FlattenMethodLock
	outcome.Visual = false
	if len(fields) != verified.FieldCount {
		return outcome, &PageOpError{
			Code:    ErrorCodeFlattenVerifyFailed,
			Message: "the lock pass changed the number of fields",
			Details: map[string]any{"expected": len(fields), "actual": verified.FieldCount},
		}
	}

	return outcome, nil
}

type flattenVerification struct {
	FlattenOutcome
	Fields []FormField
}

func verifyFlattenOutput(ctx context.Context, inputPath, outputPath string, wantPages int, expectNoAnnotations bool) (flattenVerification, *PageOpError) {
	verified := flattenVerification{}

	outDoc, pageErr := pdfedit.OpenFile(outputPath)
	if pageErr != nil {
		return verified, &PageOpError{
			Code:    ErrorCodeFlattenVerifyFailed,
			Message: fmt.Sprintf("the flattened output could not be read back"),
			Cause:   pageErr,
		}
	}
	if outDoc.PageCount() != wantPages {
		return verified, &PageOpError{
			Code:    ErrorCodeFlattenVerifyFailed,
			Message: fmt.Sprintf("the flattened output has %d pages; expected %d", outDoc.PageCount(), wantPages),
			Details: map[string]any{"expected": wantPages, "actual": outDoc.PageCount()},
		}
	}
	verified.PageCount = outDoc.PageCount()

	inDoc, inputErr := pdfedit.OpenFile(inputPath)
	if inputErr != nil {
		return verified, &PageOpError{
			Code:    ErrorCodeFlattenVerifyFailed,
			Message: "the page dimensions could not be read back",
			Cause:   inputErr,
		}
	}
	inputDims := inDoc.PageInfos()
	outputDims := outDoc.PageInfos()
	if len(inputDims) != len(outputDims) {
		return verified, &PageOpError{
			Code:    ErrorCodeFlattenVerifyFailed,
			Message: "the flattened output changed the page count",
		}
	}
	for index := range inputDims {
		if math.Abs(inputDims[index].Width-outputDims[index].Width) > 0.01 ||
			math.Abs(inputDims[index].Height-outputDims[index].Height) > 0.01 {
			return verified, &PageOpError{
				Code: ErrorCodeFlattenVerifyFailed,
				Message: fmt.Sprintf("page %d changed size (%0.1fx%0.1f to %0.1fx%0.1f)", index+1,
					inputDims[index].Width, inputDims[index].Height, outputDims[index].Width, outputDims[index].Height),
				Details: map[string]any{"page": index + 1},
			}
		}
	}

	inputDigest, inputDigestErr := pdfContentDigest(ctx, inputPath)
	outputDigest, outputDigestErr := pdfContentDigest(ctx, outputPath)
	if inputDigestErr == nil && outputDigestErr == nil {
		verified.ContentDigestChanged = inputDigest != outputDigest
		if expectNoAnnotations && inputDigest == outputDigest {
			return verified, &PageOpError{
				Code:    ErrorCodeFlattenVerifyFailed,
				Message: "the visual flatten did not change the page content",
			}
		}
	}

	annotations, annotErr := countPDFAnnotations(ctx, outputPath)
	if annotErr != nil {
		return verified, annotErr
	}
	verified.AnnotationCount = annotations
	if expectNoAnnotations && annotations != 0 {
		return verified, &PageOpError{
			Code:    ErrorCodeFlattenVerifyFailed,
			Message: fmt.Sprintf("the flattened output still has %d annotation objects", annotations),
			Details: map[string]any{"annotationCount": annotations},
		}
	}

	fields, fieldErr := ListFormFields(ctx, outputPath)
	if fieldErr == nil {
		verified.FieldCount = len(fields)
		verified.Fields = fields
	} else if fieldErr.Code == ErrorCodeFormsNoFields {
		verified.FieldCount = 0
	} else {
		return verified, fieldErr
	}

	return verified, nil
}

func countPDFAnnotations(ctx context.Context, path string) (int, *PageOpError) {
	if ctx != nil {
		if err := ctx.Err(); err != nil {
			return 0, pageOpCanceled("flatten canceled", err)
		}
	}
	doc, err := pdfedit.OpenFile(path)
	if err != nil {
		return 0, &PageOpError{
			Code:    ErrorCodeInvalidInputPDF,
			Message: fmt.Sprintf("the output PDF is not accessible: %s", filepath.Base(path)),
			Cause:   err,
		}
	}
	return doc.AnnotationCount(), nil
}

func temporaryPDFPath(outputPath string) (string, *PageOpError) {
	dir := filepath.Dir(outputPath)
	temp, err := os.CreateTemp(dir, ".fileforge-flatten-*.pdf")
	if err != nil {
		return "", &PageOpError{
			Code:    ErrorCodeOutputDirNotWritable,
			Message: fmt.Sprintf("a temporary file could not be created next to %s", filepath.Base(outputPath)),
			Cause:   err,
		}
	}
	path := temp.Name()
	if closeErr := temp.Close(); closeErr != nil {
		_ = os.Remove(path)
		return "", &PageOpError{
			Code:    ErrorCodeOutputDirNotWritable,
			Message: fmt.Sprintf("a temporary file could not be prepared next to %s", filepath.Base(outputPath)),
			Cause:   closeErr,
		}
	}
	return path, nil
}
