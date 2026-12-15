package messagespostgres

import (
	"context"
	"errors"
	"fmt"

	"github.com/AhEhIOhYou/go-message/internal/messages"
	"github.com/jackc/pgx/v5"
)

func (r *Repository) MarkRead(
	ctx context.Context,
	userID, chatID, messageID string,
) (int64, error) {
	var lastReadSeq int64

	err := r.pool.QueryRow(ctx, `
		UPDATE chat_members AS mine
		SET last_read_seq = GREATEST(mine.last_read_seq, m.seq)
		FROM messages AS m
		WHERE mine.chat_id = $1::uuid
		  AND mine.user_id = $2::uuid
		  AND m.chat_id = mine.chat_id
		  AND m.id = $3::uuid
		RETURNING mine.last_read_seq
	`, chatID, userID, messageID).Scan(&lastReadSeq)

	if errors.Is(err, pgx.ErrNoRows) {
		return 0, messages.ErrReadTargetUnavailable
	}
	if err != nil {
		return 0, fmt.Errorf("mark chat read: %w", err)
	}

	return lastReadSeq, nil
}
