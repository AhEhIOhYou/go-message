package messageshttp

import (
	"context"
	"log/slog"
	"net/http"
	"time"

	"github.com/AhEhIOhYou/go-message/internal/httpapi/httpx"
)

func MarkRead(logger *slog.Logger, service MessageService) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		userID, ok := httpx.UserID(r.Context())
		if !ok || userID == "" {
			httpx.Unauthorized(logger, w, r)
			return
		}

		var request struct {
			MessageID string `json:"message_id"`
		}
		if err := httpx.DecodeJSON(w, r, &request); err != nil {
			httpx.RespondDecodeError(logger, w, r, err)
			return
		}

		ctx, cancel := context.WithTimeout(r.Context(), 5*time.Second)
		defer cancel()

		seq, err := service.MarkRead(ctx, userID, r.PathValue("chatID"), request.MessageID)
		if err != nil {
			httpx.RespondError(logger, w, r, "messages.mark_read", err)
			return
		}

		httpx.RespondJSON(logger, w, r, http.StatusOK, map[string]int64{
			"last_read_seq": seq,
		})
	}
}
