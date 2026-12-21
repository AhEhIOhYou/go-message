package notificationspostgres

import (
	"context"
	"errors"
	"fmt"

	"github.com/AhEhIOhYou/go-message/internal/auth"
	"github.com/AhEhIOhYou/go-message/internal/notifications"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
)

type Repository struct {
	pool *pgxpool.Pool
}

func NewRepository(pool *pgxpool.Pool) *Repository {
	return &Repository{pool: pool}
}

func (r *Repository) Save(
	ctx context.Context,
	userID string,
	sessionHash []byte,
	sub notifications.Subscription,
) error {
	result, err := r.pool.Exec(ctx, `
		INSERT INTO push_subscriptions (
			endpoint,
			session_id,
			p256dh,
			auth_key
		)
		SELECT $3, s.id, $4, $5
		FROM auth_sessions AS s
		WHERE s.token_hash = $1
		  AND s.user_id = $2::uuid
		  AND s.expires_at > now()
		ON CONFLICT (endpoint) DO UPDATE SET
			session_id = EXCLUDED.session_id,
			p256dh = EXCLUDED.p256dh,
			auth_key = EXCLUDED.auth_key,
			updated_at = now()
	`, sessionHash, userID, sub.Endpoint, sub.P256DH, sub.Auth)

	if err != nil {
		var pgErr *pgconn.PgError

		if errors.As(err, &pgErr) &&
			pgErr.ConstraintName == "push_subscriptions_session_id_fkey" {
			return auth.ErrInvalidSession
		}

		return fmt.Errorf("save push subscription: %w", err)
	}

	if result.RowsAffected() == 0 {
		return auth.ErrInvalidSession
	}

	return nil
}

func (r *Repository) Remove(
	ctx context.Context,
	userID string,
	sessionHash []byte,
	endpoint string,
) error {
	_, err := r.pool.Exec(ctx, `
		DELETE FROM push_subscriptions AS p
		USING auth_sessions AS s
		WHERE p.session_id = s.id
		  AND s.token_hash = $1
		  AND s.user_id = $2::uuid
		  AND p.endpoint = $3
	`, sessionHash, userID, endpoint)

	if err != nil {
		return fmt.Errorf("remove push subscription: %w", err)
	}

	return nil
}
