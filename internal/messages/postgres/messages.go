package messagespostgres

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/AhEhIOhYou/go-message/internal/apperr"
	"github.com/AhEhIOhYou/go-message/internal/messages"
	"github.com/AhEhIOhYou/go-message/internal/realtime"
	"github.com/AhEhIOhYou/go-message/internal/realtime/outbox"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
)

const messageColumns = `
	m.id::text, m.chat_id::text, m.author_id::text,
	COALESCE(m.client_message_id::text, ''),
	CASE WHEN m.deleted_at IS NULL THEN m.body ELSE '' END,
	m.created_at, m.seq, m.edited_at, m.deleted_at, m.version,
	(
		SELECT jsonb_build_object(
			'id', original.id::text,
			'body', CASE WHEN original.deleted_at IS NULL
			             THEN left(original.body, 120) ELSE '' END,
			'deleted', original.deleted_at IS NOT NULL,
			'version', original.version
		)
		FROM messages AS original
		WHERE original.chat_id = m.chat_id
		  AND original.id = m.reply_to
		  AND m.deleted_at IS NULL
	),
	CASE WHEN m.deleted_at IS NULL
	     THEN m.mentioned_user_ids::text[] ELSE ARRAY[]::text[] END,
	CASE WHEN m.deleted_at IS NULL THEN (
		SELECT jsonb_agg(
			jsonb_build_object('kind', reaction.kind, 'userIDs', reaction.user_ids)
			ORDER BY reaction.kind
		)
		FROM (
			SELECT kind, array_agg(user_id::text ORDER BY user_id) AS user_ids
			FROM message_reactions
			WHERE message_id = m.id
			GROUP BY kind
		) AS reaction
	) END,
	CASE WHEN m.deleted_at IS NULL THEN (
		SELECT jsonb_agg(jsonb_build_object(
			'id', a.id::text,
			'name', a.name,
			'content_type', a.content_type,
			'size_bytes', a.size_bytes
		) ORDER BY a.position)
		FROM message_attachments AS a
		WHERE a.message_id = m.id
	) END
`

type Repository struct {
	pool      *pgxpool.Pool
	useOutbox bool
}

var _ messages.Repository = (*Repository)(nil)

func NewRepository(pool *pgxpool.Pool, useOutbox bool) *Repository {
	return &Repository{pool: pool, useOutbox: useOutbox}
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

	var messageID string
	err = tx.QueryRow(ctx, `
		INSERT INTO messages (
			chat_id, author_id, client_message_id, body, seq, reply_to, mentioned_user_ids
		)
		VALUES (
			$1::uuid, $2::uuid, $3::uuid, $4, $5,
			NULLIF($6::text, '')::uuid,
			`+mentionIDsSQL("$1", "$7")+`
		)
		ON CONFLICT ON CONSTRAINT messages_client_message_unique
		DO NOTHING
		RETURNING id::text`,
		chatID, authorID, input.ClientMessageID, input.Body,
		lastSeq+1, input.ReplyTo, messages.MentionNames(input.Body),
	).Scan(&messageID)

	created := err == nil

	if errors.Is(err, pgx.ErrNoRows) {
		err = tx.QueryRow(ctx, `
			SELECT m.id::text
			FROM messages AS m
			WHERE m.chat_id = $1::uuid
			AND m.author_id = $2::uuid
			AND m.client_message_id = $3::uuid
			AND COALESCE(m.original_body_hash, sha256(convert_to(m.body, 'UTF8')))
				= sha256(convert_to($4::text, 'UTF8'))
			AND m.reply_to IS NOT DISTINCT FROM NULLIF($5::text, '')::uuid
			AND ARRAY(
				SELECT a.id::text
				FROM message_attachments AS a
				WHERE a.message_id = m.id
				ORDER BY a.position
			) = COALESCE($6::text[], ARRAY[]::text[])
		`, chatID, authorID, input.ClientMessageID, input.Body, input.ReplyTo,
			input.AttachmentIDs,
		).Scan(&messageID)

		if errors.Is(err, pgx.ErrNoRows) {
			return messages.SendResult{}, messages.ErrIdempotencyConflict
		}
	}

	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) &&
		pgErr.Code == "23503" &&
		pgErr.ConstraintName == "messages_reply_same_chat" {
		return messages.SendResult{}, apperr.Invalid(
			messages.ErrInvalidMessage, "reply_to",
			"reply_to must reference a message in this chat",
		)
	}

	if err != nil {
		return messages.SendResult{}, fmt.Errorf(
			"create or find message: %w", err,
		)
	}

	if created && len(input.AttachmentIDs) > 0 {
		if err := bindAttachments(ctx, tx, messageID, chatID, authorID, input.AttachmentIDs); err != nil {
			return messages.SendResult{}, err
		}
	}

	message, err := loadMessage(ctx, tx, messageID)
	if err != nil {
		return messages.SendResult{}, fmt.Errorf("load created message: %w", err)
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

	if created && r.useOutbox {
		err := outbox.Enqueue(ctx, tx, outbox.Event{
			Type:      realtime.EventMessageCreated,
			ChatID:    chatID,
			MessageID: message.ID,
		})
		if err != nil {
			return messages.SendResult{}, fmt.Errorf("enqueue message.created: %w", err)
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
		&message.Reply,
		&message.MentionedUserIDs,
		&message.Reactions,
		&message.Attachments,
	)
	return message, err
}

func loadMessage(ctx context.Context, tx pgx.Tx, messageID string) (messages.Message, error) {
	return scanMessage(tx.QueryRow(ctx, `
		SELECT `+messageColumns+`
		FROM messages AS m
		WHERE m.id = $1::uuid
	`, messageID))
}

func bindAttachments(
	ctx context.Context,
	tx pgx.Tx,
	messageID, chatID, authorID string,
	ids []string,
) error {
	tag, err := tx.Exec(ctx, `
		UPDATE message_attachments AS a
		SET message_id = $1::uuid, position = items.position
		FROM unnest($4::text[]) WITH ORDINALITY AS items(id, position)
		WHERE a.id = items.id::uuid
		  AND a.chat_id = $2::uuid
		  AND a.uploader_id = $3::uuid
		  AND a.message_id IS NULL
		  AND a.size_bytes IS NOT NULL
		  AND a.created_at > clock_timestamp() - interval '24 hours'
	`, messageID, chatID, authorID, ids)
	if err != nil {
		return fmt.Errorf("bind attachments: %w", err)
	}
	if tag.RowsAffected() != int64(len(ids)) {
		return apperr.Invalid(
			messages.ErrInvalidMessage, "attachment_ids",
			"one or more attachments are unavailable",
		)
	}
	return nil
}
