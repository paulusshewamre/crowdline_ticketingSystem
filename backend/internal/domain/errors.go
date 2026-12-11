package domain

import (
	"errors"
	"fmt"
)

// Sentinel domain errors mapped centrally to HTTP status codes (§9.3).
var (
	ErrUnauthorized           = errors.New("unauthorized")
	ErrForbidden              = errors.New("forbidden")
	ErrNotFound               = errors.New("not found")
	ErrConflict               = errors.New("conflict")
	ErrInsufficientInventory  = errors.New("insufficient inventory")
	ErrInvalidStateTransition = errors.New("invalid state transition")
	ErrValidation             = errors.New("validation error")
	ErrSemanticRule           = errors.New("semantic rule violation")
	ErrTooManyRequests        = errors.New("too many requests")
	ErrPayloadTooLarge        = errors.New("payload too large")
	ErrUnsupportedMediaType   = errors.New("unsupported media type")
	ErrBadGateway             = errors.New("bad gateway")
	ErrGatewayTimeout         = errors.New("gateway timeout")
)

// Error wraps a sentinel domain error with a specific machine code,
// client-safe message, and optional structured details.
type Error struct {
	Sentinel error
	Code     string
	Message  string
	Details  any
}

func (e *Error) Error() string {
	if e.Message != "" {
		return e.Message
	}
	if e.Sentinel != nil {
		return e.Sentinel.Error()
	}
	return "domain error"
}

func (e *Error) Unwrap() error {
	return e.Sentinel
}

// NewError constructs a structured domain error wrapping a sentinel error.
func NewError(sentinel error, code, message string, details any) error {
	return &Error{
		Sentinel: sentinel,
		Code:     code,
		Message:  fmt.Sprint(message),
		Details:  details,
	}
}
