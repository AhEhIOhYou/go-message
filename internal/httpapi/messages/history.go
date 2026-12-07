package messageshttp

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"strconv"
	"time"

	"github.com/AhEhIOhYou/go-message/internal/httpapi/httpx"
	"github.com/AhEhIOhYou/go-message/internal/messages"
)

const historyLimit = 50

func History(
	logger *slog.Logger,
	service MessageService,
) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		userID, ok := httpx.UserID(r.Context())
		if !ok || userID == "" {
			httpx.Unauthorized(logger, w, r)
			return
		}

		limit := historyLimit
		if raw := r.URL.Query().Get("limit"); raw != "" {
			parsed, err := strconv.Atoi(raw)
			if err != nil {
				httpx.RespondJSON(logger, w, r, http.StatusBadRequest,
					httpx.ErrorResponse{Error: "invalid history query"})
				return
			}
			limit = parsed
		}

		ctx, cancel := context.WithTimeout(r.Context(), 5*time.Second)
		defer cancel()

		page, err := service.History(ctx, userID, messages.HistoryQuery{
			ChatID: r.PathValue("chatID"),
			Before: r.URL.Query().Get("before"),
			Limit:  limit,
		})

		if err != nil {
			switch {
			case errors.Is(err, messages.ErrInvalidHistoryQuery):
				httpx.RespondJSON(logger, w, r, http.StatusBadRequest,
					httpx.ErrorResponse{Error: "invalid history query"})

			case errors.Is(err, messages.ErrChatUnavailable):
				httpx.RespondJSON(logger, w, r, http.StatusNotFound,
					httpx.ErrorResponse{Error: "chat not found"})

			case errors.Is(err, context.Canceled):
				return

			case errors.Is(err, context.DeadlineExceeded):
				httpx.RespondJSON(logger, w, r, http.StatusServiceUnavailable,
					httpx.ErrorResponse{Error: "history temporarily unavailable"})

			default:
				requestID, _ := httpx.RequestID(r.Context())
				logger.Error("read history failed",
					"request_id", requestID,
					"error_type", fmt.Sprintf("%T", err),
				)

				httpx.RespondJSON(logger, w, r, http.StatusInternalServerError,
					httpx.ErrorResponse{Error: "internal server error"})
			}
			return
		}

		items := make([]messageResponse, 0, len(page.Items))
		for _, message := range page.Items {
			items = append(items, messageResponse{
				ID:              message.ID,
				ChatID:          message.ChatID,
				AuthorID:        message.AuthorID,
				ClientMessageID: message.ClientMessageID,
				Body:            message.Body,
				CreatedAt:       message.CreatedAt,
			})
		}

		w.Header().Set("Cache-Control", "no-store")

		httpx.RespondJSON(logger, w, r, http.StatusOK, map[string]any{
			"items":       items,
			"next_before": page.NextBefore,
		})
	}
}
