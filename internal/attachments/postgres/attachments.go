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

func (r *Repository) Reserve(ctx context.Context, chatID, userID, name, storage string) (string, error) {
	var id string
	err := r.pool.QueryRow(ctx, `
		INSERT INTO message_attachments (chat_id, uploader_id, name, storage)
		SELECT chat_id, user_id, $3, $4
		FROM chat_members
		WHERE chat_id = $1::uuid AND user_id = $2::uuid
		RETURNING id::text
	`, chatID, userID, name, storage).Scan(&id)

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
		SELECT a.id::text, a.name, a.content_type, a.size_bytes, a.storage
		FROM message_attachments AS a
		JOIN messages AS m ON m.chat_id = a.chat_id AND m.id = a.message_id
		JOIN chat_members AS member
		  ON member.chat_id = a.chat_id AND member.user_id = $2::uuid
		WHERE a.chat_id = $1::uuid
		  AND a.id = $3::uuid
		  AND m.deleted_at IS NULL
	`, chatID, userID, id).Scan(&file.ID, &file.Name, &file.ContentType, &file.SizeBytes, &file.Storage)

	if errors.Is(err, pgx.ErrNoRows) {
		return attachments.File{}, attachments.ErrMissing
	}
	if err != nil {
		return attachments.File{}, fmt.Errorf("find attachment: %w", err)
	}
	return file, nil
}

func (r *Repository) Prune(ctx context.Context, remove func(id, storage string) error) error {
	return pgx.BeginFunc(ctx, r.pool, func(tx pgx.Tx) error {
		rows, err := tx.Query(ctx, `
			SELECT id::text, storage
			FROM message_attachments
			WHERE message_id IS NULL AND created_at <= now() - interval '24 hours'
			ORDER BY created_at
			LIMIT 16
			FOR UPDATE SKIP LOCKED
		`)
		if err != nil {
			return err
		}

		type expired struct {
			id, storage string
		}
		files, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (expired, error) {
			var file expired
			err := row.Scan(&file.id, &file.storage)
			return file, err
		})
		if err != nil || len(files) == 0 {
			return err
		}
		ids := make([]string, 0, len(files))
		for _, file := range files {
			if err := remove(file.id, file.storage); err != nil {
				return err
			}
			ids = append(ids, file.id)
		}
		_, err = tx.Exec(ctx, `
			DELETE FROM message_attachments WHERE id = ANY($1::text[]::uuid[])
		`, ids)
		return err
	})
}
