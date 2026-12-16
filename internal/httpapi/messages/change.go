package messageshttp

import (
	"context"
	"log/slog"
	"net/http"
	"time"

	"github.com/AhEhIOhYou/go-message/internal/httpapi/httpx"
)

func ChangeMessage(logger *slog.Logger, service MessageService) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		actorID, ok := httpx.UserID(r.Context())
		if !ok || actorID == "" {
			httpx.Unauthorized(logger, w, r)
			return
		}

		chatID, messageID := r.PathValue("chatID"), r.PathValue("messageID")
		ctx, cancel := context.WithTimeout(r.Context(), 5*time.Second)
		defer cancel()

		switch r.Method {
		case http.MethodPatch:
			var request struct {
				Body string `json:"body"`
			}
			if err := httpx.DecodeJSON(w, r, &request); err != nil {
				httpx.RespondDecodeError(logger, w, r, err)
				return
			}

			message, err := service.Edit(ctx, actorID, chatID, messageID, request.Body)
			if err != nil {
				httpx.RespondError(logger, w, r, "messages.edit", err)
				return
			}
			httpx.RespondJSON(logger, w, r, http.StatusOK, ToMessageResponse(message, actorID))

		case http.MethodDelete:
			if err := service.Delete(ctx, actorID, chatID, messageID); err != nil {
				httpx.RespondError(logger, w, r, "messages.delete", err)
				return
			}
			w.WriteHeader(http.StatusNoContent)
		}
	}
}
