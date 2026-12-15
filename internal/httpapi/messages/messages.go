package messageshttp

import (
	"context"
	"log/slog"
	"net/http"
	"time"

	"github.com/AhEhIOhYou/go-message/internal/httpapi/httpx"
	"github.com/AhEhIOhYou/go-message/internal/messages"
)

type MessageService interface {
	Send(
		context.Context,
		string,
		string,
		messages.SendInput,
	) (messages.SendResult, error)
	History(
		context.Context,
		string,
		messages.HistoryQuery,
	) (messages.HistoryPage, error)
	MarkRead(
		context.Context,
		string, string, string,
	) (int64, error)
}

type messageResponse struct {
	ID              string    `json:"id"`
	ChatID          string    `json:"chat_id"`
	AuthorID        string    `json:"author_id"`
	ClientMessageID string    `json:"client_message_id,omitempty"`
	Body            string    `json:"body"`
	CreatedAt       time.Time `json:"created_at"`
	Seq 			int64 `json:"seq"`
}

func SendMessage(
	logger *slog.Logger,
	service MessageService,
) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		authorID, ok := httpx.UserID(r.Context())
		if !ok || authorID == "" {
			httpx.Unauthorized(logger, w, r)
			return
		}

		var request struct {
			ClientMessageID string `json:"client_message_id"`
			Body            string `json:"body"`
		}

		if err := httpx.DecodeJSON(w, r, &request); err != nil {
			httpx.RespondDecodeError(logger, w, r, err)
			return
		}

		ctx, cancel := context.WithTimeout(r.Context(), 5*time.Second)
		defer cancel()

		result, err := service.Send(
			ctx,
			authorID,
			r.PathValue("chatID"),
			messages.SendInput{
				ClientMessageID: request.ClientMessageID,
				Body:            request.Body,
			},
		)

		if err != nil {
			httpx.RespondError(logger, w, r, "messages.send", err)
			return
		}

		message := result.Message

		status := http.StatusOK
		if result.Created {
			status = http.StatusCreated
		}

		httpx.RespondJSON(logger, w, r, status, messageResponse{
			ID:              message.ID,
			ChatID:          message.ChatID,
			AuthorID:        message.AuthorID,
			ClientMessageID: message.ClientMessageID,
			Body:            message.Body,
			CreatedAt:       message.CreatedAt,
			Seq:       message.Seq,
		})
	}
}
