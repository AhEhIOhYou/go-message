package chatspostgres

import (
	"context"
	"fmt"

	"github.com/AhEhIOhYou/go-message/internal/chats"
)

func (r *Repository) ListForUser(
	ctx context.Context,
	userID string,
) ([]chats.Chat, error) {
	const query = `
		SELECT 
			c.id::text,
			c.kind,
			COALESCE(c.title, ''),
			c.created_by::text,
			c.created_at
		FROM chat_members AS M
		JOIN chats AS c ON c.id = m.chat_id
		WHERE m.user_id = $1
		ORDER BY c.created_at DESC, c.id DESC
	`

	rows, err := r.pool.Query(ctx, query, userID)
	if err != nil {
		return nil, fmt.Errorf("query user chats: %w", err)
	}

	defer rows.Close()

	result := make([]chats.Chat, 0)

	for rows.Next() {
		var chat chats.Chat

		if err := rows.Scan(
			&chat.ID,
			&chat.Kind,
			&chat.Title,
			&chat.CreatedBy,
			&chat.CreatedAt,
		); err != nil {
			return nil, fmt.Errorf("scan iser chat: %w", err)
		}

		result = append(result, chat)
	}

	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("read user chats: %w", err)
	}

	return result, nil
}
