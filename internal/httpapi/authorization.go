package httpapi

import (
	"log/slog"
	"net/http"
	"strings"

	authhttp "github.com/AhEhIOhYou/go-message/internal/httpapi/auth"
	"github.com/AhEhIOhYou/go-message/internal/httpapi/httpx"
)

func requireAuth(logger *slog.Logger, tokens authhttp.TokenService, next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		parts := strings.Fields(r.Header.Get("Authorization"))
		if len(parts) != 2 || !strings.EqualFold(parts[0], "Bearer") {
			httpx.Unauthorized(logger, w, r)
			return
		}

		userID, err := tokens.Parse(parts[1])
		if err != nil {
			httpx.Unauthorized(logger, w, r)
			return
		}

		ctx := httpx.WithUserID(r.Context(), userID)
		next.ServeHTTP(w, r.WithContext(ctx))
	})
}
