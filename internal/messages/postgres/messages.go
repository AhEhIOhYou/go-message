package messagespostgres

import (
	"context"
	"errors"
	"fmt"

	"github.com/AhEhIOhYou/go-message/internal/messages"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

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
	body string,
) (messages.Message, error) {
	const query = `
		INSERT INTO messages (chat_id, author_id, body) 
		SELECT m.chat_id, m.user_id, $3
		FROM chat_members as m
		WHERE m.chat_id = $1::uuid AND m.user_id = $2::uuid
		FOR KEY SHARE OF m
		RETURNING 
			id::text,
			chat_id::text,
			author_id::text,
			body,
			created_at
	`

	var message messages.Message

	err := r.pool.QueryRow(ctx, query, chatID, authorID, body).Scan(
		&message.ID,
		&message.ChatID,
		&message.AuthorID,
		&message.Body,
		&message.CreatedAt,
	)

	if errors.Is(err, pgx.ErrNoRows) {
		return messages.Message{}, messages.ErrChatUnavailable
	}

	if err != nil {
		return messages.Message{}, fmt.Errorf("insert message: %w", err)
	}

	return message, nil
}
