package apperr

import (
	"context"
	"errors"
)

type Kind string

const (
	Validation   Kind = "validation"
	Unauthorized Kind = "unauthorized"
	Forbidden    Kind = "forbidden"
	NotFound     Kind = "not_found"
	Conflict     Kind = "conflict"
	Unavailable  Kind = "unavailable"
	Internal     Kind = "internal"
	TooLarge     Kind = "too_large"
	Unsupported  Kind = "unsupported"
	RateLimited  Kind = "rate_limited"
)

type Error struct {
	Kind              Kind
	Code              string
	Message           string
	Field             string
	Cause             error
	RetryAfterSeconds int
}

func (e *Error) Error() string {
	return e.Message
}

func (e *Error) Unwrap() error {
	return e.Cause
}

func Invalid(cause error, field, message string) error {
	return &Error{
		Kind:    Validation,
		Code:    "validation_error",
		Message: message,
		Field:   field,
		Cause:   cause,
	}
}

func Describe(err error) *Error {
	var appErr *Error
	if errors.As(err, &appErr) && appErr != nil && appErr.Code != "" && appErr.Message != "" {
		switch appErr.Kind {
		case Validation, Unauthorized, Forbidden, NotFound, Conflict,
			Unavailable, Internal, TooLarge, Unsupported, RateLimited:
			return appErr
		}
	}
	if errors.Is(err, context.Canceled) {
		return &Error{
			Kind:    Unavailable,
			Code:    "request_canceled",
			Message: "operation canceled",
		}
	}

	if errors.Is(err, context.DeadlineExceeded) {
		return &Error{
			Kind:    Unavailable,
			Code:    "temporarily_unavailable",
			Message: "service temporarily unavailable",
		}
	}

	return &Error{
		Kind:    Internal,
		Code:    "internal_error",
		Message: "internal server error",
	}
}
