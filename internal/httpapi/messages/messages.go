package messageshttp

import (
	"context"
	"errors"
	"fmt"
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
		string,
	) (messages.Message, error)
	History(
		context.Context,
		string,
		messages.HistoryQuery,
	) (messages.HistoryPage, error)
}

type messageResponse struct {
	ID        string    `json:"id"`
	ChatID    string    `json:"chat_id"`
	AuthorID  string    `json:"author_id"`
	Body      string    `json:"body"`
	CreatedAt time.Time `json:"created_at"`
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
			Body string `json:"body"`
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

		message, err := service.Send(
			ctx,
			authorID,
			r.PathValue("chatID"),
			request.Body,
		)

		if err != nil {
			switch {
			case errors.Is(err, messages.ErrInvalidMessage):
				httpx.RespondJSON(logger, w, r, http.StatusBadRequest,
					httpx.ErrorResponse{Error: "invalid chat ID or message body"})

			case errors.Is(err, messages.ErrChatUnavailable):
				httpx.RespondJSON(logger, w, r, http.StatusNotFound,
					httpx.ErrorResponse{Error: "chat not found"})

			case errors.Is(err, context.Canceled):
				return

			case errors.Is(err, context.DeadlineExceeded):
				httpx.RespondJSON(logger, w, r, http.StatusServiceUnavailable,
					httpx.ErrorResponse{Error: "message sending temporarily unavailable"})

			default:
				requestID, _ := httpx.RequestID(r.Context())
				logger.Error("send message failed",
					"request_id", requestID,
					"error_type", fmt.Sprintf("%T", err),
				)

				httpx.RespondJSON(logger, w, r, http.StatusInternalServerError,
					httpx.ErrorResponse{Error: "internal server error"})
			}

			return
		}

		httpx.RespondJSON(logger, w, r, http.StatusCreated, messageResponse{
			ID:        message.ID,
			ChatID:    message.ChatID,
			AuthorID:  message.AuthorID,
			Body:      message.Body,
			CreatedAt: message.CreatedAt,
		})
	}
}
