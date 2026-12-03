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

type ChatService interface {
	CreateGroup(context.Context, string, string) (chats.Chat, error)
	ListForUser(context.Context, string) ([]chats.Chat, error)
	OpenDirect(context.Context, string, string) (chats.Chat, error)
}

type chatResponse struct {
	ID        string    `json:"id"`
	Kind      string    `json:"kind"`
	Title     string    `json:"title"`
	CreatedBy string    `json:"created_by"`
	CreatedAt time.Time `json:"created_at"`
}

func CreateGroup(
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
			Title string `json:"title"`
		}

		if err := httpx.DecodeJSON(w, r, &request); err != nil {
			status := http.StatusBadRequest
			message := "invalid JSON body"

			var sizeErr *http.MaxBytesError
			if errors.As(err, &sizeErr) {
				status = http.StatusRequestEntityTooLarge
				message = "request body is too large"
			}

			httpx.RespondJSON(logger, w, r, status, httpx.ErrorResponse{Error: message})
			return
		}

		ctx, cancel := context.WithTimeout(r.Context(), 5*time.Second)
		defer cancel()

		chat, err := service.CreateGroup(ctx, creatorID, request.Title)
		if err != nil {
			switch {
			case errors.Is(err, chats.ErrInvalidTitle):
				httpx.RespondJSON(logger, w, r, http.StatusBadRequest,
					httpx.ErrorResponse{Error: "title must contain 1–100 characters"})

			case errors.Is(err, chats.ErrCreatorNotFound):
				httpx.Unauthorized(logger, w, r)

			case errors.Is(err, context.Canceled):
				return

			case errors.Is(err, context.DeadlineExceeded):
				httpx.RespondJSON(logger, w, r, http.StatusServiceUnavailable,
					httpx.ErrorResponse{Error: "chat creation temporarily unavailable"})

			default:
				requestID, _ := httpx.RequestID(r.Context())
				logger.Error("group creation failed",
					"request_id", requestID,
					"error_type", fmt.Sprintf("%T", err),
				)

				httpx.RespondJSON(logger, w, r, http.StatusInternalServerError,
					httpx.ErrorResponse{Error: "internal server error"})
			}

			return
		}

		httpx.RespondJSON(logger, w, r, http.StatusCreated, map[string]any{
			"id":         chat.ID,
			"kind":       chat.Kind,
			"title":      chat.Title,
			"created_by": chat.CreatedBy,
			"created_at": chat.CreatedAt,
		})
	}
}

func ListChats(
	logger *slog.Logger,
	service ChatService,
) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		userID, ok := httpx.UserID(r.Context())
		if !ok || userID == "" {
			httpx.Unauthorized(logger, w, r)
			return
		}

		ctx, cancel := context.WithTimeout(r.Context(), 5*time.Second)
		defer cancel()

		result, err := service.ListForUser(ctx, userID)
		if err != nil {
			switch {
			case errors.Is(err, context.Canceled):
				return

			case errors.Is(err, context.DeadlineExceeded):
				httpx.RespondJSON(logger, w, r, http.StatusServiceUnavailable,
					httpx.ErrorResponse{Error: "chat list temporarily unavailable"})

			default:
				requestID, _ := httpx.RequestID(r.Context())
				logger.Error("list chats failed",
					"request_id", requestID,
					"error_type", fmt.Sprintf("%T", err),
				)

				httpx.RespondJSON(logger, w, r, http.StatusInternalServerError,
					httpx.ErrorResponse{Error: "internal server error"})
			}

			return
		}

		items := make([]chatResponse, 0, len(result))

		for _, chat := range result {
			items = append(items, chatResponse{
				ID:        chat.ID,
				Kind:      chat.Kind,
				Title:     chat.Title,
				CreatedBy: chat.CreatedBy,
				CreatedAt: chat.CreatedAt,
			})
		}

		w.Header().Set("Cache-Control", "no-store")

		httpx.RespondJSON(logger, w, r, http.StatusOK,
			map[string]any{"items": items})
	}
}
