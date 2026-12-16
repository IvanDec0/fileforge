package vips

import (
	"errors"
	"fmt"
)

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

func errorf(op string, cause error, format string, args ...any) error {
	msg := format
	if len(args) > 0 {
		msg = fmt.Sprintf(format, args...)
	}
	return &Error{Op: op, Message: msg, Cause: cause}
}
