package httpapi_test

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/AhEhIOhYou/go-message/internal/auth"
	"github.com/AhEhIOhYou/go-message/internal/httpapi"
)

type healthyDatabase struct{}

func (healthyDatabase) Ping(context.Context) error {
	return nil
}

type databaseStub struct {
	err error
}

func (db databaseStub) Ping(context.Context) error {
	return db.err
}

type waitingDatabase struct {
	err error
}

func (db *waitingDatabase) Ping(ctx context.Context) error {
	<-ctx.Done()

	db.err = ctx.Err()

	return db.err
}

type unusedRegistrar struct{}

func (unusedRegistrar) Register(
	context.Context,
	auth.RegisterInput,
) (auth.User, error) {
	panic("registration must not be called in health/readiness tests")
}

func TestHealthz(t *testing.T) {
	request := httptest.NewRequest(http.MethodGet, "/healthz", nil)
	response := httptest.NewRecorder()

	router := httpapi.NewRouter(
		slog.New(slog.NewTextHandler(io.Discard, nil)),
		healthyDatabase{},
		unusedRegistrar{},
		unusedAuthenticator{},
		unusedTokens{},
	)
	router.ServeHTTP(response, request)

	result := response.Result()
	defer result.Body.Close()

	if result.StatusCode != http.StatusOK {
		t.Fatalf("status = %d, want %d", result.StatusCode, http.StatusOK)
	}

	if got := result.Header.Get("Content-Type"); got != "application/json" {
		t.Fatalf("Content-Type = %q, want %q", got, "application/json")
	}

	var body struct {
		Status string `json:"status"`
	}

	if err := json.NewDecoder(result.Body).Decode(&body); err != nil {
		t.Fatalf("decode response body: %v", err)
	}

	if body.Status != "ok" {
		t.Fatalf("status body field = %q, want %q", body.Status, "ok")
	}
}

func TestReadyz(t *testing.T) {
	tests := []struct {
		name        string
		databaseErr error
		wantStatus  int
		wantBody    string
	}{
		{
			name:       "database available",
			wantStatus: http.StatusOK,
			wantBody:   "ready",
		},
		{
			name:        "database unavailable",
			databaseErr: errors.New("connection refused"),
			wantStatus:  http.StatusServiceUnavailable,
			wantBody:    "unavailable",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			logger := slog.New(slog.NewTextHandler(io.Discard, nil))
			database := databaseStub{err: tt.databaseErr}
			router := httpapi.NewRouter(logger, database, unusedRegistrar{}, unusedAuthenticator{}, unusedTokens{})

			request := httptest.NewRequest(http.MethodGet, "/readyz", nil)
			response := httptest.NewRecorder()

			router.ServeHTTP(response, request)

			result := response.Result()
			defer result.Body.Close()

			if result.StatusCode != tt.wantStatus {
				t.Fatalf(
					"status = %d, want %d",
					result.StatusCode,
					tt.wantStatus,
				)
			}

			var body struct {
				Status string `json:"status"`
			}

			if err := json.NewDecoder(result.Body).Decode(&body); err != nil {
				t.Fatalf("decode response: %v", err)
			}

			if body.Status != tt.wantBody {
				t.Fatalf(
					"body status = %q, want %q",
					body.Status,
					tt.wantBody,
				)
			}
		})
	}
}

func TestReadyzDatabaseTimeout(t *testing.T) {
	database := &waitingDatabase{}
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	router := httpapi.NewRouter(logger, database, unusedRegistrar{}, unusedAuthenticator{}, unusedTokens{})

	request := httptest.NewRequest(http.MethodGet, "/readyz", nil)
	response := httptest.NewRecorder()

	router.ServeHTTP(response, request)

	if !errors.Is(database.err, context.DeadlineExceeded) {
		t.Fatalf(
			"database error = %v, want deadline exceeded",
			database.err,
		)
	}

	if response.Code != http.StatusServiceUnavailable {
		t.Fatalf(
			"status = %d, want %d",
			response.Code,
			http.StatusServiceUnavailable,
		)
	}
}

func TestReadyzRequestCanceled(t *testing.T) {
	database := &waitingDatabase{}
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	router := httpapi.NewRouter(logger, database, unusedRegistrar{}, unusedAuthenticator{}, unusedTokens{})

	requestCtx, cancel := context.WithCancel(context.Background())
	defer cancel()

	request := httptest.NewRequest(http.MethodGet, "/readyz", nil)
	request = request.WithContext(requestCtx)

	response := httptest.NewRecorder()

	cancel()

	router.ServeHTTP(response, request)

	if !errors.Is(database.err, context.Canceled) {
		t.Fatalf(
			"database error = %v, want context canceled",
			database.err,
		)
	}

	if response.Code != http.StatusServiceUnavailable {
		t.Fatalf(
			"status = %d, want %d",
			response.Code,
			http.StatusServiceUnavailable,
		)
	}
}

type unusedAuthenticator struct{}

func (unusedAuthenticator) Authenticate(
	context.Context,
	auth.LoginInput,
) (auth.User, error) {
	panic("unexpected authentication call")
}

type unusedTokens struct{}

func (unusedTokens) Issue(string) (string, error) {
	panic("unexpected token issue")
}

func (unusedTokens) Parse(string) (string, error) {
	panic("unexpected token parsing")
}
