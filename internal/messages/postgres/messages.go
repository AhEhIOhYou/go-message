package messagespostgres

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/AhEhIOhYou/go-message/internal/messages"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

const messageColumns = `
	id::text, chat_id::text, author_id::text,
	COALESCE(client_message_id::text, ''),
	CASE WHEN deleted_at IS NULL THEN body ELSE '' END,
	created_at, seq, edited_at, deleted_at, version
`

type Repository struct {
	pool *pgxpool.Pool
}

var _ messages.Repository = (*Repository)(nil)

func NewRepository(pool *pgxpool.Pool) *Repository {
	return &Repository{pool: pool}
}

func (r *Repository) Create(
	ctx context.Context,
	authorID string,
	chatID string,
	input messages.SendInput,
) (messages.SendResult, error) {
	tx, err := r.pool.BeginTx(ctx, pgx.TxOptions{
		IsoLevel: pgx.ReadCommitted,
	})
	if err != nil {
		return messages.SendResult{}, fmt.Errorf(
			"begin message creation: %w", err,
		)
	}

	defer func() {
		cleanupCtx, cancel := context.WithTimeout(
			context.Background(),
			2*time.Second,
		)
		defer cancel()

		_ = tx.Rollback(cleanupCtx)
	}()

	var lastSeq int64

	err = tx.QueryRow(ctx, `
		SELECT last_message_seq
		FROM chats
		WHERE id = $1::uuid
		FOR NO KEY UPDATE
	`, chatID).Scan(&lastSeq)
	if errors.Is(err, pgx.ErrNoRows) {
		return messages.SendResult{}, messages.ErrChatUnavailable
	}
	if err != nil {
		return messages.SendResult{}, fmt.Errorf("lock chat for message creation: %w", err)
	}

	var memberID string

	err = tx.QueryRow(ctx, `
        SELECT user_id::text
        FROM chat_members
        WHERE chat_id = $1::uuid
          AND user_id = $2::uuid
        FOR KEY SHARE
    `, chatID, authorID).Scan(&memberID)

	if errors.Is(err, pgx.ErrNoRows) {
		return messages.SendResult{}, messages.ErrChatUnavailable
	}
	if err != nil {
		return messages.SendResult{}, fmt.Errorf(
			"check message author membership: %w", err,
		)
	}

	message, err := scanMessage(tx.QueryRow(ctx, `
        INSERT INTO messages (
            chat_id,
            author_id,
            client_message_id,
            body,
			seq
        )
        VALUES ($1::uuid, $2::uuid, $3::uuid, $4, $5)
        ON CONFLICT ON CONSTRAINT messages_client_message_unique
        DO NOTHING
            RETURNING `+
		messageColumns,
		chatID, authorID,
		input.ClientMessageID,
		input.Body, lastSeq+1,
	),
	)

	created := err == nil

	if errors.Is(err, pgx.ErrNoRows) {
		message, err = scanMessage(tx.QueryRow(ctx, `
			SELECT `+messageColumns+`
			FROM messages
			WHERE chat_id = $1::uuid
			AND author_id = $2::uuid
			AND client_message_id = $3::uuid
			AND COALESCE(original_body_hash, sha256(convert_to(body, 'UTF8')))
				= sha256(convert_to($4::text, 'UTF8'))
		`, chatID, authorID, input.ClientMessageID, input.Body))

		if errors.Is(err, pgx.ErrNoRows) {
			return messages.SendResult{}, messages.ErrIdempotencyConflict
		}
	}

	if err != nil {
		return messages.SendResult{}, fmt.Errorf(
			"create or find message: %w", err,
		)
	}

	if created {
		_, err := tx.Exec(ctx, `
			UPDATE chats
			SET last_message_seq = $2
			WHERE id = $1::uuid
		`, chatID, message.Seq)
		if err != nil {
			return messages.SendResult{}, fmt.Errorf("advance chat message sequence: %w", err)
		}
	}

	if err := tx.Commit(ctx); err != nil {
		return messages.SendResult{}, fmt.Errorf(
			"commit message creation: %w", err,
		)
	}

	return messages.SendResult{
		Message: message,
		Created: created,
	}, nil
}

func scanMessage(row pgx.Row) (messages.Message, error) {
	var message messages.Message

	err := row.Scan(
		&message.ID,
		&message.ChatID,
		&message.AuthorID,
		&message.ClientMessageID,
		&message.Body,
		&message.CreatedAt,
		&message.Seq,
		&message.EditedAt,
		&message.DeletedAt,
		&message.Version,
	)

	return message, err
}
