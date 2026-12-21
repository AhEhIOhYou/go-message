package notificationshttp

import (
	"context"
	"log/slog"
	"net/http"
	"time"

	authhttp "github.com/AhEhIOhYou/go-message/internal/httpapi/auth"
	"github.com/AhEhIOhYou/go-message/internal/httpapi/httpx"
	"github.com/AhEhIOhYou/go-message/internal/notifications"
)

func PublicKey(
	logger *slog.Logger,
	service *notifications.Service,
) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		httpx.RespondJSON(logger, w, r, http.StatusOK,
			map[string]string{
				"public_key": service.PublicKey(),
			})
	}
}

func Subscription(
	logger *slog.Logger,
	service *notifications.Service,
) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		userID, ok := httpx.UserID(r.Context())
		if !ok {
			httpx.Unauthorized(logger, w, r)
			return
		}

		var input struct {
			Endpoint string `json:"endpoint"`
			P256DH   string `json:"p256dh"`
			Auth     string `json:"auth"`
		}

		if err := httpx.DecodeJSON(w, r, &input); err != nil {
			httpx.RespondDecodeError(logger, w, r, err)
			return
		}

		ctx, cancel := context.WithTimeout(
			r.Context(), 5*time.Second,
		)
		defer cancel()

		refresh := authhttp.ReadRefreshCookie(r)

		var err error

		switch r.Method {
		case http.MethodPut:
			err = service.Subscribe(ctx, userID, refresh,
				notifications.Subscription{
					Endpoint: input.Endpoint,
					P256DH:   input.P256DH,
					Auth:     input.Auth,
				})

		case http.MethodDelete:
			err = service.Unsubscribe(
				ctx, userID, refresh, input.Endpoint,
			)
		}

		if err != nil {
			httpx.RespondError(
				logger, w, r, "push.subscription", err,
			)
			return
		}

		w.WriteHeader(http.StatusNoContent)
	}
}
