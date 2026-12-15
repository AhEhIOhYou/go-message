package messageshttp

import (
	"context"
	"log/slog"
	"net/http"
	"strconv"
	"time"

	"github.com/AhEhIOhYou/go-message/internal/apperr"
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
				httpx.RespondError(logger, w, r, "messages.history",
					apperr.Invalid(messages.ErrInvalidHistoryQuery, "limit", "limit must be an integer"))
				return
			}
			limit = parsed
		}

		ctx, cancel := context.WithTimeout(r.Context(), 5*time.Second)
		defer cancel()

		page, err := service.History(ctx, userID, messages.HistoryQuery{
			ChatID: r.PathValue("chatID"),
			Before: r.URL.Query().Get("before"),
			Search: r.URL.Query().Get("q"),
			Limit:  limit,
		})

		if err != nil {
			httpx.RespondError(logger, w, r, "messages.history", err)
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
				Seq:       message.Seq,
			})
		}

		w.Header().Set("Cache-Control", "no-store")

		httpx.RespondJSON(logger, w, r, http.StatusOK, map[string]any{
			"items":       items,
			"next_before": page.NextBefore,
		})
	}
}
