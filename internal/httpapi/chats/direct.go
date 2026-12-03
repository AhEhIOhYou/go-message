package chatshttp

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"time"

	"github.com/AhEhIOhYou/go-message/internal/chats"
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
			status := http.StatusBadRequest

			var sizeErr *http.MaxBytesError
			if errors.As(err, &sizeErr) {
				status = http.StatusRequestEntityTooLarge
			}

			httpx.RespondJSON(logger, w, r, status,
				httpx.ErrorResponse{Error: "invalid request body"})
			return
		}

		ctx, cancel := context.WithTimeout(r.Context(), 5*time.Second)
		defer cancel()

		chat, err := service.OpenDirect(ctx, creatorID, request.UserID)
		if err != nil {
			switch {
			case errors.Is(err, chats.ErrInvalidPeer):
				httpx.RespondJSON(logger, w, r, http.StatusBadRequest,
					httpx.ErrorResponse{Error: "invalid chat participant"})

			case errors.Is(err, chats.ErrPeerNotFound):
				httpx.RespondJSON(logger, w, r, http.StatusNotFound,
					httpx.ErrorResponse{Error: "user not found"})

			case errors.Is(err, chats.ErrCreatorNotFound):
				httpx.Unauthorized(logger, w, r)

			case errors.Is(err, context.Canceled):
				return

			case errors.Is(err, context.DeadlineExceeded):
				httpx.RespondJSON(logger, w, r, http.StatusServiceUnavailable,
					httpx.ErrorResponse{Error: "chat temporarily unavailable"})

			default:
				requestID, _ := httpx.RequestID(r.Context())
				logger.Error("open direct chat failed",
					"request_id", requestID,
					"error_type", fmt.Sprintf("%T", err),
				)

				httpx.RespondJSON(logger, w, r, http.StatusInternalServerError,
					httpx.ErrorResponse{Error: "internal server error"})
			}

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
