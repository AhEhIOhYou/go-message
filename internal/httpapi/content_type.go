package httpapi

import (
	"log/slog"
	"mime"
	"net/http"

	"github.com/AhEhIOhYou/go-message/internal/httpapi/httpx"
)

func requireJSON(logger *slog.Logger, next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mediaType, _, err := mime.ParseMediaType(r.Header.Get("Content-Type"))
		if err != nil || mediaType != "application/json" {
			httpx.RespondJSON(logger, w, r, http.StatusUnsupportedMediaType,
				httpx.ErrorResponse{Error: "Content-Type must be application/json"})
			return
		}

		next.ServeHTTP(w, r)
	})
}
