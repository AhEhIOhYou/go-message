package messagespostgres

import (
	"context"
	"errors"

	"github.com/AhEhIOhYou/go-message/internal/messages"
	"github.com/jackc/pgx/v5"
)

func (r *Repository) LoadRealtimeMessage(ctx context.Context, chatID, messageID string) (messages.Message, error) {
	message, err := scanMessage(r.pool.QueryRow(ctx, `
		SELECT `+messageColumns+`
		FROM messages AS m
		WHERE m.chat_id = $1::uuid AND m.id = $2::uuid
	`, chatID, messageID))
	if errors.Is(err, pgx.ErrNoRows) {
		return messages.Message{}, messages.ErrMessageUnavailable
	}
	return message, err
}

func (r *Repository) CanRead(ctx context.Context, chatID, userID string) (bool, error) {
	var allowed bool
	err := r.pool.QueryRow(ctx, `
		SELECT EXISTS (
			SELECT 1 FROM chat_members WHERE chat_id = $1::uuid AND user_id = $2::uuid
		)
	`, chatID, userID).Scan(&allowed)
	return allowed, err
}
