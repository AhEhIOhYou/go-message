package authhttp

import (
	"log/slog"
	"net/http"

	"github.com/AhEhIOhYou/go-message/internal/httpapi/httpx"
)

func Me(logger *slog.Logger) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		userID, ok := httpx.UserID(r.Context())
		if !ok || userID == "" {
			httpx.Unauthorized(logger, w, r)
			return
		}

		w.Header().Set("Cache-Control", "no-store")

		httpx.RespondJSON(logger, w, r, http.StatusOK,
			map[string]string{"id": userID})
	}
}
