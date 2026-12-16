package chatshttp

import (
	"context"
	"log/slog"
	"net/http"
	"time"

	"github.com/AhEhIOhYou/go-message/internal/apperr"
	"github.com/AhEhIOhYou/go-message/internal/httpapi/httpx"
)

func RenameGroup(logger *slog.Logger, service ChatService) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		actorID, ok := httpx.UserID(r.Context())
		if !ok || actorID == "" {
			httpx.Unauthorized(logger, w, r)
			return
		}

		var input struct {
			Title string `json:"title"`
		}
		if err := httpx.DecodeJSON(w, r, &input); err != nil {
			httpx.RespondDecodeError(logger, w, r, err)
			return
		}

		ctx, cancel := context.WithTimeout(r.Context(), 5*time.Second)
		defer cancel()

		if err := service.RenameGroup(ctx, actorID, r.PathValue("chatID"), input.Title); err != nil {
			httpx.RespondError(logger, w, r, "chats.rename_group", err)
			return
		}

		w.WriteHeader(http.StatusNoContent)
	}
}

func GrantAdmin(logger *slog.Logger, service ChatService) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		actorID, ok := httpx.UserID(r.Context())
		if !ok || actorID == "" {
			httpx.Unauthorized(logger, w, r)
			return
		}

		ctx, cancel := context.WithTimeout(r.Context(), 5*time.Second)
		defer cancel()

		err := service.GrantAdmin(ctx, actorID, r.PathValue("chatID"), r.PathValue("userID"))
		if err != nil {
			httpx.RespondError(logger, w, r, "chats.grant_admin", err)
			return
		}

		w.WriteHeader(http.StatusNoContent)
	}
}

func SetMuted(logger *slog.Logger, service ChatService) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		userID, ok := httpx.UserID(r.Context())
		if !ok || userID == "" {
			httpx.Unauthorized(logger, w, r)
			return
		}

		var input struct {
			Muted *bool `json:"muted"`
		}
		if err := httpx.DecodeJSON(w, r, &input); err != nil {
			httpx.RespondDecodeError(logger, w, r, err)
			return
		}
		if input.Muted == nil {
			httpx.RespondError(logger, w, r, "chats.set_muted",
				apperr.Invalid(nil, "muted", "muted is required"))
			return
		}

		ctx, cancel := context.WithTimeout(r.Context(), 5*time.Second)
		defer cancel()

		if err := service.SetMuted(ctx, userID, r.PathValue("chatID"), *input.Muted); err != nil {
			httpx.RespondError(logger, w, r, "chats.set_muted", err)
			return
		}

		w.WriteHeader(http.StatusNoContent)
	}
}
