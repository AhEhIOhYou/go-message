package authpostgres

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/AhEhIOhYou/go-message/internal/auth"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

type SessionRepository struct {
	pool *pgxpool.Pool
}

func NewSessionRepository(pool *pgxpool.Pool) *SessionRepository {
	return &SessionRepository{pool: pool}
}

func (r *SessionRepository) CreateSession(ctx context.Context, hash []byte, userID string, expiresAt time.Time) error {
	_, err := r.pool.Exec(ctx, `
		INSERT INTO auth_sessions (token_hash, user_id, expires_at) VALUES ($1, $2::uuid, $3)
	`, hash, userID, expiresAt)
	if err != nil {
		return fmt.Errorf("create session: %w", err)
	}
	return nil
}

func (r *SessionRepository) RotateSession(ctx context.Context, oldHash, newHash []byte) (string, time.Time, error) {
	var userID string
	var expiresAt time.Time
	err := r.pool.QueryRow(ctx, `
		UPDATE auth_sessions SET token_hash = $2
		WHERE token_hash = $1 AND expires_at > now()
		RETURNING user_id::text, expires_at
	`, oldHash, newHash).Scan(&userID, &expiresAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", time.Time{}, auth.ErrInvalidSession
	}
	if err != nil {
		return "", time.Time{}, fmt.Errorf("rotate session: %w", err)
	}
	return userID, expiresAt, nil
}

func (r *SessionRepository) DeleteSession(ctx context.Context, hash []byte) error {
	_, err := r.pool.Exec(ctx, `DELETE FROM auth_sessions WHERE token_hash = $1`, hash)
	if err != nil {
		return fmt.Errorf("delete session: %w", err)
	}
	return nil
}

func (r *SessionRepository) Prune(ctx context.Context) error {
	_, err := r.pool.Exec(ctx, `DELETE FROM auth_sessions WHERE expires_at <= now()`)
	return err
}
