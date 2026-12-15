package httpx_test

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/AhEhIOhYou/go-message/internal/apperr"
	"github.com/AhEhIOhYou/go-message/internal/httpapi/httpx"
)

func TestRespondErrorContract(t *testing.T) {
	tests := []struct {
		kind   apperr.Kind
		status int
	}{
		{apperr.Validation, 400}, {apperr.Unauthorized, 401},
		{apperr.Forbidden, 403}, {apperr.NotFound, 404},
		{apperr.Conflict, 409}, {apperr.TooLarge, 413},
		{apperr.Unsupported, 415}, {apperr.Internal, 500},
		{apperr.Unavailable, 503},
	}
	for _, tt := range tests {
		t.Run(string(tt.kind), func(t *testing.T) {
			var logs bytes.Buffer
			logger := slog.New(slog.NewJSONHandler(&logs, nil))
			r := httptest.NewRequest(http.MethodPost, "/", strings.NewReader(`{"password":"secret-password"}`))
			r = r.WithContext(httpx.WithRequestID(r.Context(), "request-1"))
			w := httptest.NewRecorder()
			err := fmt.Errorf("service: %w", &apperr.Error{
				Kind: tt.kind, Code: "test_code", Message: "public reason", Field: "password",
			})
			httpx.RespondError(logger, w, r, "test.operation", err)
			if w.Code != tt.status || w.Header().Get("Content-Type") != "application/json" {
				t.Fatalf("response = %d, %v", w.Code, w.Header())
			}
			var body httpx.ErrorResponse
			if err := json.Unmarshal(w.Body.Bytes(), &body); err != nil {
				t.Fatal(err)
			}
			if body.Error != "public reason" || body.Code != "test_code" || body.Field != "password" {
				t.Fatalf("body = %#v", body)
			}
			if tt.status == 401 && w.Header().Get("WWW-Authenticate") != "Bearer" {
				t.Fatal("missing Bearer challenge")
			}
			for _, required := range []string{"request-1", "test.operation", "test_code", "public reason"} {
				if !strings.Contains(logs.String(), required) {
					t.Fatalf("missing %q in log: %s", required, logs.String())
				}
			}
			if strings.Contains(logs.String(), "secret-password") {
				t.Fatal("request password was logged")
			}
		})
	}
}

func TestUnexpectedErrorIsPrivateButDiagnosable(t *testing.T) {
	var logs bytes.Buffer
	logger := slog.New(slog.NewJSONHandler(&logs, nil))
	w := httptest.NewRecorder()
	r := httptest.NewRequest(http.MethodGet, "/", nil)
	httpx.RespondError(logger, w, r, "storage.read", errors.New("private database diagnostic"))
	if w.Code != 500 || strings.Contains(w.Body.String(), "private") {
		t.Fatalf("unexpected response: %d %s", w.Code, w.Body.String())
	}
	if !strings.Contains(logs.String(), "private database diagnostic") {
		t.Fatalf("diagnostic missing from server log: %s", logs.String())
	}
}

func TestDisconnectedRequestDoesNotWriteError(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	r := httptest.NewRequest(http.MethodGet, "/", nil).WithContext(ctx)
	w := httptest.NewRecorder()
	httpx.RespondError(slog.Default(), w, r, "test", context.Canceled)
	if w.Body.Len() != 0 || len(w.Header()) != 0 {
		t.Fatalf("response written after client cancellation: %s", w.Body.String())
	}
}
