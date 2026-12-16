package messageshttp

import (
	"context"
	"log/slog"
	"net/http"
	"time"

	"github.com/AhEhIOhYou/go-message/internal/httpapi/httpx"
)

func SetReaction(logger *slog.Logger, service MessageService) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		userID, ok := httpx.UserID(r.Context())
		if !ok || userID == "" {
			httpx.Unauthorized(logger, w, r)
			return
		}

		ctx, cancel := context.WithTimeout(r.Context(), 5*time.Second)
		defer cancel()

		message, err := service.SetReaction(
			ctx, userID, r.PathValue("chatID"), r.PathValue("messageID"),
			r.PathValue("reaction"), r.Method == http.MethodPut,
		)
		if err != nil {
			httpx.RespondError(logger, w, r, "messages.set_reaction", err)
			return
		}

		httpx.RespondJSON(logger, w, r, http.StatusOK, ToMessageResponse(message, userID))
	}
}
