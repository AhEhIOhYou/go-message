package attachmentspostgres

import (
	"context"
	"errors"
	"fmt"

	"github.com/AhEhIOhYou/go-message/internal/attachments"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

type Repository struct{ pool *pgxpool.Pool }

func NewRepository(pool *pgxpool.Pool) *Repository {
	return &Repository{pool: pool}
}

func (r *Repository) Reserve(ctx context.Context, chatID, userID, name string) (string, error) {
	var id string
	err := r.pool.QueryRow(ctx, `
		INSERT INTO message_attachments (chat_id, uploader_id, name)
		SELECT chat_id, user_id, $3
		FROM chat_members
		WHERE chat_id = $1::uuid AND user_id = $2::uuid
		RETURNING id::text
	`, chatID, userID, name).Scan(&id)

	if errors.Is(err, pgx.ErrNoRows) {
		return "", attachments.ErrMissing
	}
	if err != nil {
		return "", fmt.Errorf("reserve attachment: %w", err)
	}
	return id, nil
}

func (r *Repository) MarkReady(ctx context.Context, file attachments.File) error {
	tag, err := r.pool.Exec(ctx, `
		UPDATE message_attachments
		SET content_type = $2, size_bytes = $3
		WHERE id = $1::uuid AND size_bytes IS NULL
	`, file.ID, file.ContentType, file.SizeBytes)

	if err != nil {
		return fmt.Errorf("mark attachment ready: %w", err)
	}
	if tag.RowsAffected() == 0 {
		return attachments.ErrMissing
	}
	return nil
}

func (r *Repository) Find(ctx context.Context, chatID, userID, id string) (attachments.File, error) {
	var file attachments.File
	err := r.pool.QueryRow(ctx, `
		SELECT a.id::text, a.name, a.content_type, a.size_bytes
		FROM message_attachments AS a
		JOIN messages AS m ON m.chat_id = a.chat_id AND m.id = a.message_id
		JOIN chat_members AS member
		  ON member.chat_id = a.chat_id AND member.user_id = $2::uuid
		WHERE a.chat_id = $1::uuid
		  AND a.id = $3::uuid
		  AND m.deleted_at IS NULL
	`, chatID, userID, id).Scan(&file.ID, &file.Name, &file.ContentType, &file.SizeBytes)

	if errors.Is(err, pgx.ErrNoRows) {
		return attachments.File{}, attachments.ErrMissing
	}
	if err != nil {
		return attachments.File{}, fmt.Errorf("find attachment: %w", err)
	}
	return file, nil
}

func (r *Repository) Prune(ctx context.Context, remove func(string) error) error {
	return pgx.BeginFunc(ctx, r.pool, func(tx pgx.Tx) error {
		rows, err := tx.Query(ctx, `
			SELECT id::text
			FROM message_attachments
			WHERE message_id IS NULL AND created_at <= now() - interval '24 hours'
			ORDER BY created_at
			LIMIT 100
			FOR UPDATE SKIP LOCKED
		`)
		if err != nil {
			return err
		}

		ids, err := pgx.CollectRows(rows, pgx.RowTo[string])
		if err != nil || len(ids) == 0 {
			return err
		}
		for _, id := range ids {
			if err := remove(id); err != nil {
				return err
			}
		}
		_, err = tx.Exec(ctx, `
			DELETE FROM message_attachments WHERE id = ANY($1::text[]::uuid[])
		`, ids)
		return err
	})
}
