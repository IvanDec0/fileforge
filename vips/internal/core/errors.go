package core

import "errors"

// Sentinel errors returned by the library. Use errors.Is to test them.
var (
	ErrClosed            = errors.New("vips: image is closed")
	ErrEmptyInput        = errors.New("vips: empty input")
	ErrUnsupportedFormat = errors.New("vips: unsupported format")
	ErrUnsupportedSave   = errors.New("vips: format cannot be saved by this libvips build")
	ErrUnsupportedLoad   = errors.New("vips: format cannot be loaded by this libvips build")
	ErrInvalidOption     = errors.New("vips: invalid option")
	ErrDimensionTooLarge = errors.New("vips: requested dimension exceeds configured maximum")
	ErrCGORequired       = errors.New("vips: libvips support requires cgo")
)

// Error wraps an operation failure with the operation name and optional cause.
type Error struct {
	Op      string
	Message string
	Cause   error
}

func (e *Error) Error() string {
	if e == nil {
		return ""
	}
	switch {
	case e.Message == "" && e.Cause != nil:
		return "vips: " + e.Op + ": " + e.Cause.Error()
	case e.Message != "" && e.Cause != nil:
		return "vips: " + e.Op + ": " + e.Message + ": " + e.Cause.Error()
	case e.Message != "":
		return "vips: " + e.Op + ": " + e.Message
	case e.Cause != nil:
		return "vips: " + e.Op + ": " + e.Cause.Error()
	default:
		return "vips: " + e.Op + " failed"
	}
}

func (e *Error) Unwrap() error {
	if e == nil {
		return nil
	}
	return e.Cause
}

// NewError builds a typed Error with operation name, message and optional cause.
func NewError(op, message string, cause error) *Error {
	return &Error{Op: op, Message: message, Cause: cause}
}
