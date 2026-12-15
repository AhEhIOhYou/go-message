package httpapi

import (
	"log/slog"
	"mime"
	"net/http"

	"github.com/AhEhIOhYou/go-message/internal/apperr"
	"github.com/AhEhIOhYou/go-message/internal/httpapi/httpx"
)

func requireJSON(logger *slog.Logger, next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mediaType, _, err := mime.ParseMediaType(r.Header.Get("Content-Type"))
		if err != nil || mediaType != "application/json" {
			httpx.RespondError(logger, w, r, "http.content_type", &apperr.Error{
				Kind: apperr.Unsupported, Code: "unsupported_media_type", Message: "Content-Type must be application/json",
			})
			return
		}

		next.ServeHTTP(w, r)
	})
}
