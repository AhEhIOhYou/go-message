package chatspostgres

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/AhEhIOhYou/go-message/internal/chats"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
)

type Repository struct {
	pool *pgxpool.Pool
}

var _ chats.Repository = (*Repository)(nil)

func NewRepository(pool *pgxpool.Pool) *Repository {
	return &Repository{pool: pool}
}

func (r *Repository) CreateGroup(
	ctx context.Context,
	creatorID string,
	title string,
) (chats.Chat, error) {
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return chats.Chat{}, fmt.Errorf("begin group creation: %w", err)
	}

	defer func() {
		cleanupCtx, cancel := context.WithTimeout(
			context.Background(),
			2*time.Second,
		)

		defer cancel()

		_ = tx.Rollback(cleanupCtx)
	}()

	const createChat = `
		INSERT INTO chats (kind, title, created_by)
		VALUES ('group', $1, $2)
		RETURNING id::text, kind, title, created_by::text, created_at
	`

	var chat chats.Chat

	err = tx.QueryRow(ctx, createChat, title, creatorID).Scan(
		&chat.ID,
		&chat.Kind,
		&chat.Title,
		&chat.CreatedBy,
		&chat.CreatedAt,
	)

	if err != nil {

		var pgErr *pgconn.PgError
		if errors.As(err, &pgErr) &&
			pgErr.Code == "23503" &&
			pgErr.ConstraintName == "chats_created_by_fkey" {
			return chats.Chat{}, chats.ErrCreatorNotFound
		}

		return chats.Chat{}, fmt.Errorf("insert group: %w", err)
	}

	const createAdmin = `
		INSERT INTO chat_members (chat_id, user_id, role)
		VALUES ($1, $2, 'admin')
	`

	if _, err := tx.Exec(ctx, createAdmin, chat.ID, creatorID); err != nil {
		return chats.Chat{}, fmt.Errorf("insert group administrator: %w", err)
	}

	if err := tx.Commit(ctx); err != nil {
		return chats.Chat{}, fmt.Errorf("commit group creation: %w", err)
	}

	return chat, nil
}
