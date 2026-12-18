package httpapi_test

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/AhEhIOhYou/go-message/internal/httpapi"
)

func TestMessengerRouter(t *testing.T) {
	api := startIntegration(t)

	equal(t, api.call(account{}, http.MethodGet, "/healthz", nil, http.StatusOK)["status"], "ok")
	equal(t, api.call(account{}, http.MethodGet, "/readyz", nil, http.StatusOK)["status"], "ready")

	api.call(account{}, http.MethodGet, "/me", nil, http.StatusUnauthorized)
	api.call(account{token: "invalid-token"}, http.MethodGet, "/me", nil, http.StatusUnauthorized)
	who := api.register("alice")
	profile := api.call(who, http.MethodGet, "/me", nil, http.StatusOK)
	equal(t, profile["id"], who.id)
	equal(t, profile["username"], "alice")
	equal(t, profile["display_name"], "alice")

	api.db.Close()
	equal(t, api.call(account{}, http.MethodGet, "/readyz", nil, http.StatusServiceUnavailable)["status"], "unavailable")
	equal(t, api.call(account{}, http.MethodGet, "/healthz", nil, http.StatusOK)["status"], "ok")
}

type pingFunc func(context.Context) error

func (ping pingFunc) Ping(ctx context.Context) error {
	return ping(ctx)
}

func TestReadyzContext(t *testing.T) {
	tests := []struct {
		name      string
		cancel    bool
		wantError error
	}{
		{name: "timeout", wantError: context.DeadlineExceeded},
		{name: "request canceled", cancel: true, wantError: context.Canceled},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var pingError error
			router := newTestRouter(t, httpapi.Dependencies{
				Database: pingFunc(func(ctx context.Context) error {
					select {
					case <-ctx.Done():
						pingError = ctx.Err()
					case <-time.After(5 * time.Second):
						t.Fatal("database ping context was not canceled")
					}
					return pingError
				}),
			})

			ctx, cancel := context.WithCancel(t.Context())
			defer cancel()
			if tt.cancel {
				cancel()
			}
			request := httptest.NewRequestWithContext(ctx, http.MethodGet, "/readyz", nil)
			response := httptest.NewRecorder()
			router.ServeHTTP(response, request)

			equal(t, pingError, tt.wantError)
			equal(t, response.Code, http.StatusServiceUnavailable)
		})
	}
}
