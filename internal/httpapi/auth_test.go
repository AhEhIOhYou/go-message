package httpapi_test

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/AhEhIOhYou/go-message/internal/apperr"
	"github.com/AhEhIOhYou/go-message/internal/auth"
	"github.com/AhEhIOhYou/go-message/internal/httpapi"
	"github.com/AhEhIOhYou/go-message/internal/httpapi/httpx"
)

type registrarFunc func(
	context.Context,
	auth.RegisterInput,
) (auth.User, error)

func (f registrarFunc) Register(
	ctx context.Context,
	input auth.RegisterInput,
) (auth.User, error) {
	return f(ctx, input)
}

func TestRegisterHTTPSuccess(t *testing.T) {
	wantInput := auth.RegisterInput{
		Email:       "IVAN@EXAMPLE.COM",
		Password:    "long password phrase",
		DisplayName: "Иван",
	}

	user := auth.User{
		ID:          "550e8400-e29b-41d4-a716-446655440000",
		Email:       "ivan@example.com",
		DisplayName: "Иван",
		CreatedAt:   time.Date(2026, 11, 19, 12, 0, 0, 0, time.UTC),
	}

	var receivedInput auth.RegisterInput
	var receivedRequestID string
	var calls int

	registrar := registrarFunc(func(
		ctx context.Context,
		input auth.RegisterInput,
	) (auth.User, error) {
		calls++
		receivedInput = input
		receivedRequestID, _ = httpx.RequestID(ctx)

		if _, ok := ctx.Deadline(); !ok {
			t.Fatal("registration context has no deadline")
		}

		return user, nil
	})

	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	router := newTestRouter(t, httpapi.Dependencies{
		Logger:    logger,
		Registrar: registrar,
	})

	request := httptest.NewRequest(
		http.MethodPost,
		"/auth/register",
		strings.NewReader(`{
			"email": "IVAN@EXAMPLE.COM",
			"password": "long password phrase",
			"display_name": "Иван"
		}`),
	)
	request.Header.Set("Content-Type", "application/json; charset=utf-8")

	response := httptest.NewRecorder()
	router.ServeHTTP(response, request)

	if response.Code != http.StatusCreated {
		t.Fatalf("status = %d, want 201", response.Code)
	}

	if calls != 1 {
		t.Fatalf("service calls = %d, want 1", calls)
	}

	if receivedInput != wantInput {
		t.Fatal("service received unexpected registration input")
	}

	if got := response.Header().Get("Content-Type"); got != "application/json" {
		t.Fatalf("Content-Type = %q, want application/json", got)
	}

	if response.Header().Get("X-Request-ID") == "" {
		t.Fatal("response has no request ID")
	}
	if receivedRequestID != response.Header().Get("X-Request-ID") {
		t.Fatal("service context and response have different request IDs")
	}

	var body map[string]string
	if err := json.Unmarshal(response.Body.Bytes(), &body); err != nil {
		t.Fatalf("decode response: %v", err)
	}

	wantBody := map[string]string{
		"id":           user.ID,
		"email":        user.Email,
		"display_name": user.DisplayName,
		"created_at":   "2026-11-19T12:00:00Z",
	}

	if len(body) != len(wantBody) {
		t.Fatal("response contains missing or unexpected fields")
	}

	for field, want := range wantBody {
		if got := body[field]; got != want {
			t.Fatalf("response field %q = %q, want %q", field, got, want)
		}
	}
}

func TestRegisterHTTPFailures(t *testing.T) {
	const validBody = `{
		"email": "ivan@example.com",
		"password": "long password phrase",
		"display_name": "Иван"
	}`

	tests := []struct {
		name        string
		contentType string
		body        string
		serviceErr  error
		wantStatus  int
		wantError   string
		wantCode    string
		wantField   string
		wantCalls   int
	}{
		{
			name:       "missing content type",
			body:       validBody,
			wantStatus: http.StatusUnsupportedMediaType,
			wantError:  "Content-Type must be application/json",
			wantCode:   "unsupported_media_type",
		},
		{
			name:        "unsupported content type",
			contentType: "text/plain",
			body:        validBody,
			wantStatus:  http.StatusUnsupportedMediaType,
			wantError:   "Content-Type must be application/json",
			wantCode:    "unsupported_media_type",
		},
		{
			name:        "empty body",
			contentType: "application/json",
			wantStatus:  http.StatusBadRequest,
			wantError:   "invalid JSON body",
			wantCode:    "invalid_json",
		},
		{
			name:        "malformed JSON",
			contentType: "application/json",
			body:        `{"email":`,
			wantStatus:  http.StatusBadRequest,
			wantError:   "invalid JSON body",
			wantCode:    "invalid_json",
		},
		{
			name:        "unknown field",
			contentType: "application/json",
			body:        `{"unexpected": true}`,
			wantStatus:  http.StatusBadRequest,
			wantError:   "invalid JSON body",
			wantCode:    "invalid_json",
		},
		{
			name:        "multiple JSON values",
			contentType: "application/json",
			body:        validBody + `{}`,
			wantStatus:  http.StatusBadRequest,
			wantError:   "invalid JSON body",
			wantCode:    "invalid_json",
		},
		{
			name:        "body exceeds limit",
			contentType: "application/json",
			body:        `{"password":"` + strings.Repeat("a", 16*1024) + `"}`,
			wantStatus:  http.StatusRequestEntityTooLarge,
			wantError:   "request body is too large",
			wantCode:    "body_too_large",
		},
		{
			name:        "trailing whitespace exceeds limit",
			contentType: "application/json",
			body:        validBody + strings.Repeat(" ", 16*1024),
			wantStatus:  http.StatusRequestEntityTooLarge,
			wantError:   "request body is too large",
			wantCode:    "body_too_large",
		},
		{
			name:        "invalid registration data",
			contentType: "application/json",
			body:        validBody,
			serviceErr:  fmt.Errorf("validate registration: %w", auth.ErrInvalidInput),
			wantStatus:  http.StatusBadRequest,
			wantError:   "invalid registration data",
			wantCode:    "validation_error",
			wantCalls:   1,
		},
		{
			name:        "validation details through service wrapper",
			contentType: "application/json",
			body:        validBody,
			serviceErr: fmt.Errorf("validate registration: %w", apperr.Invalid(
				auth.ErrInvalidInput, "password", "password must contain at least 12 characters",
			)),
			wantStatus: http.StatusBadRequest,
			wantError:  "password must contain at least 12 characters",
			wantCode:   "validation_error",
			wantField:  "password",
			wantCalls:  1,
		},
		{
			name:        "email taken",
			contentType: "application/json",
			body:        validBody,
			serviceErr:  fmt.Errorf("create user: %w", auth.ErrEmailTaken),
			wantStatus:  http.StatusConflict,
			wantError:   "email already taken",
			wantCode:    "email_taken",
			wantCalls:   1,
		},
		{
			name:        "deadline exceeded",
			contentType: "application/json",
			body:        validBody,
			serviceErr:  fmt.Errorf("create user: %w", context.DeadlineExceeded),
			wantStatus:  http.StatusServiceUnavailable,
			wantError:   "service temporarily unavailable",
			wantCode:    "temporarily_unavailable",
			wantCalls:   1,
		},
		{
			name:        "unexpected internal error",
			contentType: "application/json",
			body:        validBody,
			serviceErr:  errors.New("private database diagnostic"),
			wantStatus:  http.StatusInternalServerError,
			wantError:   "internal server error",
			wantCode:    "internal_error",
			wantCalls:   1,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var calls int

			registrar := registrarFunc(func(
				context.Context,
				auth.RegisterInput,
			) (auth.User, error) {
				calls++

				return auth.User{}, tt.serviceErr
			})

			logger := slog.New(slog.NewTextHandler(io.Discard, nil))
			router := newTestRouter(t, httpapi.Dependencies{
				Logger:    logger,
				Registrar: registrar,
			})

			request := httptest.NewRequest(
				http.MethodPost,
				"/auth/register",
				strings.NewReader(tt.body),
			)

			if tt.contentType != "" {
				request.Header.Set("Content-Type", tt.contentType)
			}

			response := httptest.NewRecorder()
			router.ServeHTTP(response, request)

			if response.Code != tt.wantStatus {
				t.Fatalf(
					"status = %d, want %d",
					response.Code,
					tt.wantStatus,
				)
			}

			if calls != tt.wantCalls {
				t.Fatalf("service calls = %d, want %d", calls, tt.wantCalls)
			}

			if got := response.Header().Get("Content-Type"); got != "application/json" {
				t.Fatalf("Content-Type = %q, want application/json", got)
			}

			var body map[string]string
			if err := json.Unmarshal(response.Body.Bytes(), &body); err != nil {
				t.Fatalf("decode error response: %v", err)
			}

			wantFields := 2
			if tt.wantField != "" {
				wantFields++
			}
			if len(body) != wantFields || body["error"] != tt.wantError ||
				body["code"] != tt.wantCode || body["field"] != tt.wantField {
				t.Fatalf("unexpected error response: %s", response.Body.String())
			}
		})
	}
}

func TestRegisterHTTPShortPassword(t *testing.T) {
	// This input must fail before either password hashing or storage is called.
	service := auth.NewService(nil, nil)
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	router := newTestRouter(t, httpapi.Dependencies{Logger: logger, Registrar: service})
	r := httptest.NewRequest(http.MethodPost, "/auth/register", strings.NewReader(
		`{"email":"ivan2@example.com","password":"test2","display_name":"Test2"}`,
	))
	r.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()
	router.ServeHTTP(w, r)
	var body httpx.ErrorResponse
	if err := json.Unmarshal(w.Body.Bytes(), &body); err != nil {
		t.Fatal(err)
	}
	if w.Code != http.StatusBadRequest || body.Code != "validation_error" || body.Field != "password" ||
		body.Error != "password must contain at least 12 characters" {
		t.Fatalf("response = %d %#v", w.Code, body)
	}
}
