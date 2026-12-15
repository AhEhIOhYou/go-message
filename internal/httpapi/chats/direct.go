package chatshttp

import (
	"context"
	"log/slog"
	"net/http"
	"time"

	"github.com/AhEhIOhYou/go-message/internal/httpapi/httpx"
)

func OpenDirect(
	logger *slog.Logger,
	service ChatService,
) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		creatorID, ok := httpx.UserID(r.Context())
		if !ok || creatorID == "" {
			httpx.Unauthorized(logger, w, r)
			return
		}

		var request struct {
			UserID string `json:"user_id"`
		}

		if err := httpx.DecodeJSON(w, r, &request); err != nil {
			httpx.RespondDecodeError(logger, w, r, err)
			return
		}

		ctx, cancel := context.WithTimeout(r.Context(), 5*time.Second)
		defer cancel()

		chat, err := service.OpenDirect(ctx, creatorID, request.UserID)
		if err != nil {
			httpx.RespondError(logger, w, r, "chats.open_direct", err)
			return
		}

		httpx.RespondJSON(logger, w, r, http.StatusOK, chatResponse{
			ID:        chat.ID,
			Kind:      chat.Kind,
			Title:     chat.Title,
			CreatedBy: chat.CreatedBy,
			CreatedAt: chat.CreatedAt,
		})
	}
}
