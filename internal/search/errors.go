package search

import "fileforge-desktop/internal/models"

// Service and query error codes. They are stable enough for the UI and tests.
const (
	CodeStoreUnavailable = "SEARCH_STORE_UNAVAILABLE"
	CodeStoreFailed      = "SEARCH_STORE_FAILED"
	CodeRootInvalid      = "SEARCH_ROOT_INVALID"
	CodeRootExists       = "SEARCH_ROOT_EXISTS"
	CodeRootOverlap      = "SEARCH_ROOT_OVERLAP"
	CodeRootNotFound     = "SEARCH_ROOT_NOT_FOUND"
	CodeNoRoots          = "SEARCH_NO_ROOTS"
	CodeIndexBusy        = "SEARCH_INDEX_BUSY"
	CodeUnavailable      = "SEARCH_UNAVAILABLE"
	CodeQueryEmpty       = "SEARCH_QUERY_EMPTY"
	CodeQueryTooLong     = "SEARCH_QUERY_TOO_LONG"
	CodeQueryInvalid     = "SEARCH_QUERY_INVALID"
	CodeFilterInvalid    = "SEARCH_FILTER_INVALID"
	CodeCancelled        = "SEARCH_CANCELLED"
	CodeNoRun            = "SEARCH_NO_ACTIVE_RUN"
)

// Per-file extraction error codes stored in the files table.
const (
	FileErrorInputTooLarge    = "SEARCH_INPUT_TOO_LARGE"
	FileErrorReadFailed       = "SEARCH_READ_FAILED"
	FileErrorBinary           = "SEARCH_SKIPPED_BINARY"
	FileErrorEncoding         = "SEARCH_SKIPPED_ENCODING"
	FileErrorUnsupported      = "SEARCH_UNSUPPORTED_FORMAT"
	FileErrorHTMLInvalid      = "SEARCH_HTML_INVALID"
	FileErrorEPUBInvalid      = "SEARCH_EPUB_INVALID"
	FileErrorDOCXInvalid      = "SEARCH_DOCX_INVALID"
	FileErrorPDFEncrypted     = "SEARCH_PDF_ENCRYPTED"
	FileErrorPDFInvalid       = "SEARCH_PDF_INVALID"
	FileErrorPDFNoText        = "SEARCH_PDF_NO_TEXT"
	FileErrorPDFTextLimit     = "SEARCH_PDF_TEXT_LIMIT"
	FileErrorSubtitlesInvalid = "SEARCH_SUBTITLES_INVALID"
)

// Error is the package's typed error. The app service maps it to
// models.SearchError.
type Error struct {
	Code    string
	Message string
}

func (e *Error) Error() string {
	if e == nil {
		return ""
	}

	return e.Message
}

// ToModel converts the error into the Wails DTO shape.
func (e *Error) ToModel() *models.SearchError {
	if e == nil {
		return nil
	}

	return &models.SearchError{Code: e.Code, Message: e.Message}
}
