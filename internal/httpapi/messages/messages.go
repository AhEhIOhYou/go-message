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
		messages.SendInput,
	) (messages.SendResult, error)
	History(
		context.Context,
		string,
		messages.HistoryQuery,
	) (messages.HistoryPage, error)
}

type messageResponse struct {
	ID              string    `json:"id"`
	ChatID          string    `json:"chat_id"`
	AuthorID        string    `json:"author_id"`
	ClientMessageID string    `json:"client_message_id,omitempty"`
	Body            string    `json:"body"`
	CreatedAt       time.Time `json:"created_at"`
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
			switch {
			case errors.Is(err, messages.ErrInvalidMessage):
				httpx.RespondJSON(logger, w, r, http.StatusBadRequest,
					httpx.ErrorResponse{Error: "invalid chat ID, client_message_id or message body"})

			case errors.Is(err, messages.ErrChatUnavailable):
				httpx.RespondJSON(logger, w, r, http.StatusNotFound,
					httpx.ErrorResponse{Error: "chat not found"})

			case errors.Is(err, context.Canceled):
				return

			case errors.Is(err, context.DeadlineExceeded):
				httpx.RespondJSON(logger, w, r, http.StatusServiceUnavailable,
					httpx.ErrorResponse{Error: "message sending temporarily unavailable"})
			case errors.Is(err, messages.ErrIdempotencyConflict):
				httpx.RespondJSON(logger, w, r, http.StatusConflict,
					httpx.ErrorResponse{Error: "client_message_id already used with another body"})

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
		})
	}
}
