package vips

import "fileforge-desktop/vips/internal/core"

// Sentinel errors returned by the library. Use errors.Is to test them.
var (
	ErrClosed            = core.ErrClosed
	ErrEmptyInput        = core.ErrEmptyInput
	ErrUnsupportedFormat = core.ErrUnsupportedFormat
	ErrUnsupportedSave   = core.ErrUnsupportedSave
	ErrUnsupportedLoad   = core.ErrUnsupportedLoad
	ErrInvalidOption     = core.ErrInvalidOption
	ErrDimensionTooLarge = core.ErrDimensionTooLarge
	ErrCGORequired       = core.ErrCGORequired
)

// Error wraps an operation failure with the operation name and optional cause.
type Error = core.Error
