package messagespostgres

import (
	"context"
	"errors"
	"fmt"

	"github.com/AhEhIOhYou/go-message/internal/messages"
	"github.com/jackc/pgx/v5"
)

func (r *Repository) SetReaction(
	ctx context.Context,
	actorID, chatID, messageID, kind string,
	active bool,
) (messages.ReactionResult, error) {
	query := `DELETE FROM message_reactions
		WHERE message_id = $1::uuid AND user_id = $2::uuid AND kind = $3`
	if active {
		query = `INSERT INTO message_reactions (message_id, user_id, kind)
			VALUES ($1::uuid, $2::uuid, $3)
			ON CONFLICT (message_id, kind, user_id) DO NOTHING`
	}

	var result messages.ReactionResult
	err := pgx.BeginTxFunc(ctx, r.pool, pgx.TxOptions{IsoLevel: pgx.ReadCommitted}, func(tx pgx.Tx) error {
		var id string
		err := tx.QueryRow(ctx, `
			SELECT m.id::text
			FROM messages AS m
			WHERE m.id = $1::uuid
			  AND m.chat_id = $2::uuid
			  AND m.deleted_at IS NULL
			  AND EXISTS (
			      SELECT 1 FROM chat_members AS member
			      WHERE member.chat_id = m.chat_id AND member.user_id = $3::uuid
			      FOR KEY SHARE
			  )
			FOR NO KEY UPDATE OF m
		`, messageID, chatID, actorID).Scan(&id)
		if errors.Is(err, pgx.ErrNoRows) {
			return messages.ErrMessageUnavailable
		}
		if err != nil {
			return fmt.Errorf("lock message for reaction: %w", err)
		}

		tag, err := tx.Exec(ctx, query, id, actorID, kind)
		if err != nil {
			return fmt.Errorf("write reaction: %w", err)
		}
		result.Changed = tag.RowsAffected() != 0
		if result.Changed {
			if _, err := tx.Exec(ctx, `
				UPDATE messages SET version = version + 1 WHERE id = $1::uuid
			`, id); err != nil {
				return fmt.Errorf("advance message version: %w", err)
			}
		}

		result.Message, err = loadMessage(ctx, tx, id)
		return err
	})
	if err != nil {
		return messages.ReactionResult{}, fmt.Errorf("set reaction: %w", err)
	}
	return result, nil
}
