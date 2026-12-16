package httpx

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"strconv"

	"github.com/AhEhIOhYou/go-message/internal/apperr"
)

type ErrorResponse struct {
	Error      string `json:"error"`
	Code       string `json:"code"`
	Field      string `json:"field,omitempty"`
	RetryAfter int    `json:"retry_after,omitempty"`
}

func RespondError(logger *slog.Logger, w http.ResponseWriter, r *http.Request, operation string, err error) {
	if errors.Is(r.Context().Err(), context.Canceled) {
		return
	}

	description := apperr.Describe(err)
	status := statusFor(description.Kind)
	if status == http.StatusUnauthorized {
		w.Header().Set("WWW-Authenticate", "Bearer")
	}
	requestID, _ := RequestID(r.Context())
	apperr.Log(logger, operation, err, "request_id", requestID)

	if status == http.StatusTooManyRequests && description.RetryAfterSeconds > 0 {
		w.Header().Set("Retry-After", strconv.Itoa(description.RetryAfterSeconds))
	}

	RespondJSON(logger, w, r, status, ErrorResponse{
		Error:      description.Message,
		Code:       description.Code,
		Field:      description.Field,
		RetryAfter: description.RetryAfterSeconds,
	})
}

func RespondDecodeError(logger *slog.Logger, w http.ResponseWriter, r *http.Request, err error) {
	description := &apperr.Error{
		Kind: apperr.Validation, Code: "invalid_json", Message: "invalid JSON body",
	}
	var sizeErr *http.MaxBytesError
	if errors.As(err, &sizeErr) {
		description.Kind = apperr.TooLarge
		description.Code = "body_too_large"
		description.Message = "request body is too large"
	}
	RespondError(logger, w, r, "http.decode_json", description)
}

func Unauthorized(logger *slog.Logger, w http.ResponseWriter, r *http.Request) {
	RespondError(logger, w, r, "http.authenticate", &apperr.Error{
		Kind: apperr.Unauthorized, Code: "authentication_required", Message: "authentication required",
	})
}

func statusFor(kind apperr.Kind) int {
	switch kind {
	case apperr.Validation:
		return http.StatusBadRequest
	case apperr.Unauthorized:
		return http.StatusUnauthorized
	case apperr.Forbidden:
		return http.StatusForbidden
	case apperr.NotFound:
		return http.StatusNotFound
	case apperr.Conflict:
		return http.StatusConflict
	case apperr.Unavailable:
		return http.StatusServiceUnavailable
	case apperr.TooLarge:
		return http.StatusRequestEntityTooLarge
	case apperr.Unsupported:
		return http.StatusUnsupportedMediaType
	case apperr.RateLimited:
		return http.StatusTooManyRequests
	default:
		return http.StatusInternalServerError
	}
}
