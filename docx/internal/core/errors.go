// Package core defines the pure-Go domain model shared by the DOCX library:
// units, colors, enums, options, errors and document structure types.
package core

import (
	"errors"
	"fmt"
)

// Sentinel errors returned by the library. Use errors.Is to test them.
var (
	ErrInvalidOption   = errors.New("docx: invalid option")
	ErrInvalidState    = errors.New("docx: invalid state")
	ErrNotFound        = errors.New("docx: not found")
	ErrInvalidPackage  = errors.New("docx: invalid package")
	ErrInvalidDocument = errors.New("docx: invalid document")
	ErrUnsupported     = errors.New("docx: unsupported")
	ErrClosed          = errors.New("docx: document is closed")
	ErrResourceLimit   = errors.New("docx: resource limit exceeded")
	ErrIO              = errors.New("docx: I/O error")
)

// Error wraps an operation failure with context and an optional sentinel cause.
type Error struct {
	Op      string
	Message string
	Cause   error
}

func (e *Error) Error() string {
	if e == nil {
		return ""
	}
	if e.Message == "" && e.Cause == nil {
		return e.Op
	}
	if e.Message == "" {
		if e.Op == "" {
			return e.Cause.Error()
		}
		return e.Op + ": " + e.Cause.Error()
	}
	if e.Cause == nil {
		if e.Op == "" {
			return e.Message
		}
		return e.Op + ": " + e.Message
	}
	if e.Op == "" {
		return e.Message + ": " + e.Cause.Error()
	}
	return e.Op + ": " + e.Message + ": " + e.Cause.Error()
}

func (e *Error) Unwrap() error { return e.Cause }

// Errorf creates a typed error wrapping cause.
func Errorf(op, message string, cause error) error {
	return &Error{Op: op, Message: message, Cause: cause}
}

// WrapError creates a typed error with only a cause.
func WrapError(op string, cause error) error {
	if cause == nil {
		return nil
	}
	return &Error{Op: op, Cause: cause}
}

// NewError creates a typed error.
func NewError(op, message string, cause error) error {
	return &Error{Op: op, Message: message, Cause: cause}
}

// ValidateNotNil returns a typed error when value is nil.
func ValidateNotNil(op string, value any, what string) error {
	if value == nil {
		return fmt.Errorf("%w: %s: %s is nil", ErrInvalidOption, op, what)
	}
	return nil
}
