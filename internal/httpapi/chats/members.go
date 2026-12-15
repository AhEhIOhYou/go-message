package chatshttp

import (
	"context"
	"log/slog"
	"net/http"
	"time"

	"github.com/AhEhIOhYou/go-message/internal/httpapi/httpx"
)

func AddMember(
	logger *slog.Logger,
	service ChatService,
) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		actorID, ok := httpx.UserID(r.Context())
		if !ok || actorID == "" {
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

		ctx, cancel := context.WithTimeout(
			r.Context(),
			5*time.Second,
		)
		defer cancel()

		err := service.AddMember(
			ctx,
			actorID,
			r.PathValue("chatID"),
			request.UserID,
		)
		if err != nil {
			httpx.RespondError(logger, w, r, "chats.add_member", err)
			return
		}

		w.WriteHeader(http.StatusNoContent)
	}
}

func RemoveMember(
	logger *slog.Logger,
	service ChatService,
) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		actorID, ok := httpx.UserID(r.Context())
		if !ok || actorID == "" {
			httpx.Unauthorized(logger, w, r)
			return
		}

		ctx, cancel := context.WithTimeout(
			r.Context(),
			5*time.Second,
		)
		defer cancel()

		err := service.RemoveMember(
			ctx,
			actorID,
			r.PathValue("chatID"),
			r.PathValue("userID"),
		)
		if err != nil {
			httpx.RespondError(logger, w, r, "chats.remove_member", err)
			return
		}

		w.WriteHeader(http.StatusNoContent)
	}
}
