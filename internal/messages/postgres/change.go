package messagespostgres

import (
	"context"
	"errors"
	"fmt"

	"github.com/AhEhIOhYou/go-message/internal/messages"
	"github.com/jackc/pgx/v5"
)

const ownActiveMessage = `
	WHERE m.author_id = $1::uuid
	  AND m.chat_id = $2::uuid
	  AND m.id = $3::uuid
	  AND m.deleted_at IS NULL
	  AND EXISTS (
	      SELECT 1
	      FROM chat_members AS member
	      WHERE member.chat_id = m.chat_id
	        AND member.user_id = m.author_id
	      FOR KEY SHARE
	  )
`

func (r *Repository) Edit(
	ctx context.Context,
	actorID, chatID, messageID, body string,
) (messages.Message, error) {
	var message messages.Message
	err := pgx.BeginTxFunc(ctx, r.pool, pgx.TxOptions{IsoLevel: pgx.ReadCommitted}, func(tx pgx.Tx) error {
		tag, err := tx.Exec(ctx, `
			UPDATE messages AS m
			SET body = $4,
			    mentioned_user_ids = `+mentionIDsSQL("m.chat_id", "$5")+`,
			    edited_at = now(),
			    version = m.version + 1,
			    original_body_hash = COALESCE(
			        m.original_body_hash, sha256(convert_to(m.body, 'UTF8'))
			    )
		`+ownActiveMessage, actorID, chatID, messageID, body, messages.MentionNames(body))
		if err != nil {
			return err
		}
		if tag.RowsAffected() == 0 {
			return messages.ErrMessageUnavailable
		}

		message, err = loadMessage(ctx, tx, messageID)
		return err
	})
	if err != nil {
		return messages.Message{}, fmt.Errorf("edit message: %w", err)
	}
	return message, nil
}

func (r *Repository) Delete(
	ctx context.Context,
	actorID, chatID, messageID string,
) (messages.Message, error) {
	return scanChangedMessage(r.pool.QueryRow(ctx, `
		UPDATE messages AS m
		SET deleted_at = now(),
		    version = m.version + 1
	`+ownActiveMessage+` RETURNING `+messageColumns, actorID, chatID, messageID))
}

func scanChangedMessage(row pgx.Row) (messages.Message, error) {
	message, err := scanMessage(row)
	if errors.Is(err, pgx.ErrNoRows) {
		return messages.Message{}, messages.ErrMessageUnavailable
	}
	if err != nil {
		return messages.Message{}, fmt.Errorf("change message: %w", err)
	}

	return message, nil
}
