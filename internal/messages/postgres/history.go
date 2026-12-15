package messagespostgres

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/AhEhIOhYou/go-message/internal/apperr"
	"github.com/AhEhIOhYou/go-message/internal/messages"
	"github.com/jackc/pgx/v5"
)

func (r *Repository) History(
	ctx context.Context,
	userID string,
	query messages.HistoryQuery,
) ([]messages.Message, error) {
	var result []messages.Message
	err := pgx.BeginTxFunc(
		ctx,
		r.pool,
		pgx.TxOptions{
			IsoLevel:   pgx.RepeatableRead,
			AccessMode: pgx.ReadOnly,
		},
		func(tx pgx.Tx) error {
			var allowed bool

			err := tx.QueryRow(ctx, `
				SELECT EXISTS (
					SELECT 1
					FROM chat_members
					WHERE chat_id = $1::uuid
					  AND user_id = $2::uuid
				)
			`, query.ChatID, userID).Scan(&allowed)
			if err != nil {
				return err
			}

			if !allowed {
				return messages.ErrChatUnavailable
			}

			var beforeTime time.Time

			if query.Before != "" {
				err := tx.QueryRow(ctx, `
					SELECT created_at
					FROM messages
					WHERE chat_id = $1::uuid
					  AND id = $2::uuid
				`, query.ChatID, query.Before).Scan(&beforeTime)

				if errors.Is(err, pgx.ErrNoRows) {
					return apperr.Invalid(messages.ErrInvalidHistoryQuery, "before", "before must reference a message in this chat")
				}
				if err != nil {
					return err
				}
			}

			sql := `
				SELECT
					id::text,
					chat_id::text,
					author_id::text,
					COALESCE(client_message_id::text, ''),
					body,
					created_at
				FROM messages
				WHERE chat_id = $1::uuid
			`
			args := []any{query.ChatID, query.Limit}

			if query.Before != "" {
				sql += `
					AND (created_at, id) < ($3::timestamptz, $4::uuid)
				`
				args = append(args, beforeTime, query.Before)
			}

			sql += `
				ORDER BY created_at DESC, id DESC
				LIMIT $2
			`

			rows, err := tx.Query(ctx, sql, args...)
			if err != nil {
				return err
			}
			defer rows.Close()

			result = make([]messages.Message, 0)

			for rows.Next() {
				var message messages.Message

				if err := rows.Scan(
					&message.ID,
					&message.ChatID,
					&message.AuthorID,
					&message.ClientMessageID,
					&message.Body,
					&message.CreatedAt,
				); err != nil {
					return err
				}

				result = append(result, message)
			}

			return rows.Err()
		},
	)

	if err != nil {
		return nil, fmt.Errorf("read message history: %w", err)
	}

	return result, nil
}
