package apperr_test

import (
	"context"
	"errors"
	"fmt"
	"testing"

	"github.com/AhEhIOhYou/go-message/internal/apperr"
)

func TestWrappedValidationPreservesCauseAndDetails(t *testing.T) {
	cause := errors.New("invalid registration")
	err := fmt.Errorf("register: %w", apperr.Invalid(cause, "password", "password is too short"))
	if !errors.Is(err, cause) {
		t.Fatal("original error is missing from chain")
	}
	var detail *apperr.Error
	if !errors.As(err, &detail) || detail.Field != "password" || detail.Code != "validation_error" {
		t.Fatalf("unexpected details: %#v", detail)
	}
	if got := apperr.Describe(err); got != detail {
		t.Fatalf("Describe returned %#v, want extracted error", got)
	}
}

func TestDescribeFallbacks(t *testing.T) {
	tests := []struct {
		name string
		err  error
		kind apperr.Kind
		code string
	}{
		{"deadline", fmt.Errorf("storage: %w", context.DeadlineExceeded), apperr.Unavailable, "temporarily_unavailable"},
		{"canceled", context.Canceled, apperr.Unavailable, "request_canceled"},
		{"unknown", errors.New("private database diagnostic"), apperr.Internal, "internal_error"},
		{"invalid category", &apperr.Error{Kind: "typo", Code: "private", Message: "private diagnostic"}, apperr.Internal, "internal_error"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := apperr.Describe(tt.err)
			if got.Kind != tt.kind || got.Code != tt.code {
				t.Fatalf("Describe = %#v", got)
			}
			if tt.kind == apperr.Internal && got.Message != "internal server error" {
				t.Fatalf("internal detail exposed: %q", got.Message)
			}
		})
	}
}
