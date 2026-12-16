package docx

import "fileforge-desktop/docx/internal/core"

// Sentinel errors returned by the library. Use errors.Is to test them.
var (
	ErrInvalidOption   = core.ErrInvalidOption
	ErrInvalidState    = core.ErrInvalidState
	ErrNotFound        = core.ErrNotFound
	ErrInvalidPackage  = core.ErrInvalidPackage
	ErrInvalidDocument = core.ErrInvalidDocument
	ErrUnsupported     = core.ErrUnsupported
	ErrClosed          = core.ErrClosed
	ErrResourceLimit   = core.ErrResourceLimit
	ErrIO              = core.ErrIO
)

// Error wraps an operation failure with context and an optional cause.
type Error = core.Error
