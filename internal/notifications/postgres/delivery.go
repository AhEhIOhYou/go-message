package notificationspostgres

import (
	"context"
	"fmt"

	"github.com/AhEhIOhYou/go-message/internal/notifications"
	"github.com/jackc/pgx/v5"
)

func (r *Repository) Targets(
	ctx context.Context,
	chatID string,
	messageID string,
	endpoint string,
) ([]notifications.Target, error) {
	rows, err := r.pool.Query(ctx, `
		SELECT
			p.endpoint,
			p.p256dh,
			p.auth_key,
			p.session_id::text,
			p.updated_at,
			m.body
		FROM messages AS m
		JOIN chat_members AS cm
			ON cm.chat_id = m.chat_id
		JOIN auth_sessions AS s
			ON s.user_id = cm.user_id
		JOIN push_subscriptions AS p
			ON p.session_id = s.id
		WHERE m.chat_id = $1::uuid
			AND m.id = $2::uuid
			AND m.deleted_at IS NULL
			AND cm.user_id <> m.author_id
			AND cm.muted = false
			AND cm.last_read_seq < m.seq
			AND cm.joined_at <= m.created_at
			AND s.expires_at > now()
			AND p.created_at <= m.created_at
			AND m.created_at > now() - interval '10 minutes'
			AND ($3::text = '' OR p.endpoint = $3)
	`, chatID, messageID, endpoint)

	if err != nil {
		return nil, fmt.Errorf("select push targets: %w", err)
	}

	return pgx.CollectRows(rows, func(row pgx.CollectableRow) (notifications.Target, error) {
		var target notifications.Target

		err := row.Scan(
			&target.Endpoint,
			&target.P256DH,
			&target.Auth,
			&target.SessionID,
			&target.UpdatedAt,
			&target.Body,
		)

		return target, err
	})
}

func (r *Repository) RemoveExpired(
	ctx context.Context,
	target notifications.Target,
) error {
	_, err := r.pool.Exec(ctx, `
		DELETE FROM push_subscriptions
		WHERE endpoint = $1
			AND session_id = $2::uuid
			AND updated_at = $3
	`, target.Endpoint, target.SessionID, target.UpdatedAt)

	if err != nil {
		return fmt.Errorf("remove expired subscription: %w", err)
	}

	return nil
}
