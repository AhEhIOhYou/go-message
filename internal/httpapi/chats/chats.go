package chatshttp

import (
	"context"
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
	AddMember(context.Context, string, string, string) error
	RemoveMember(context.Context, string, string, string) error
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
			httpx.RespondDecodeError(logger, w, r, err)
			return
		}

		ctx, cancel := context.WithTimeout(r.Context(), 5*time.Second)
		defer cancel()

		chat, err := service.CreateGroup(ctx, creatorID, request.Title)
		if err != nil {
			httpx.RespondError(logger, w, r, "chats.create_group", err)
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
			httpx.RespondError(logger, w, r, "chats.list", err)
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
