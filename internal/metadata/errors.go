// Package metadata provides read-only metadata inspection and lossless or
// library-backed metadata scrubbing for images, PDFs and DOCX documents.
// Container parsing and rewriting are delegated to go-vips, go-pdfgen and
// go-docx; FileForge only normalizes the reports, enforces options, verifies
// the produced bytes by re-inspecting them and publishes outputs atomically.
package metadata

import (
	"fmt"
)

// Stable detail codes. They are registered in models.canonicalMetadataCodes so
// the UI and retry policy can classify every failure.
const (
	ErrorCodeUnsupportedFormat   = "METADATA_UNSUPPORTED_FORMAT"
	ErrorCodeScrubUnsupported    = "METADATA_SCRUB_UNSUPPORTED"
	ErrorCodeEncrypted           = "METADATA_ENCRYPTED"
	ErrorCodeInvalidInput        = "METADATA_INVALID_INPUT"
	ErrorCodeReadFailed          = "METADATA_READ_FAILED"
	ErrorCodeScrubFailed         = "METADATA_SCRUB_FAILED"
	ErrorCodeVerifyFailed        = "METADATA_VERIFY_FAILED"
	ErrorCodeInputRequired       = "METADATA_INPUT_REQUIRED"
	ErrorCodeInputLimit          = "METADATA_INPUT_LIMIT"
	ErrorCodeModeInvalid         = "METADATA_MODE_INVALID"
	ErrorCodeOptionInvalid       = "METADATA_OPTION_INVALID"
	ErrorCodeOutputDirInvalid    = "METADATA_OUTPUT_DIR_INVALID"
	ErrorCodeOutputExists        = "METADATA_OUTPUT_EXISTS"
	ErrorCodeOutputCollidesInput = "METADATA_OUTPUT_COLLIDES_INPUT"
	ErrorCodeCancelled           = "METADATA_CANCELLED"
)

// MetadataError is a typed metadata failure with a stable detail code.
type MetadataError struct {
	Code    string
	Message string
	Details map[string]any
	Cause   error
}

func (e *MetadataError) Error() string {
	if e == nil {
		return ""
	}
	if e.Cause == nil {
		return e.Message
	}

	return fmt.Sprintf("%s: %v", e.Message, e.Cause)
}

func (e *MetadataError) Unwrap() error {
	if e == nil {
		return nil
	}

	return e.Cause
}

func metadataError(code, message string, cause error) *MetadataError {
	return &MetadataError{Code: code, Message: message, Cause: cause}
}

func metadataErrorWithDetails(code, message string, details map[string]any, cause error) *MetadataError {
	return &MetadataError{Code: code, Message: message, Details: details, Cause: cause}
}

func scrubUnsupportedError(format string) *MetadataError {
	return metadataErrorWithDetails(
		ErrorCodeScrubUnsupported,
		fmt.Sprintf("metadata scrubbing is not supported for %s", format),
		map[string]any{"format": format},
		nil,
	)
}

func encryptedError(format string) *MetadataError {
	return metadataErrorWithDetails(
		ErrorCodeEncrypted,
		"the PDF is encrypted; decrypt it with PDF Protect before inspecting or scrubbing metadata",
		map[string]any{"format": format},
		nil,
	)
}

func verifyFailedError(format string, residual []string) *MetadataError {
	residualCopy := append([]string(nil), residual...)
	return metadataErrorWithDetails(
		ErrorCodeVerifyFailed,
		fmt.Sprintf("the scrubbed %s still contains metadata that should have been removed", format),
		map[string]any{"format": format, "residualCategories": residualCopy},
		nil,
	)
}
