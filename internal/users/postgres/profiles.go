package userspostgres

import (
	"context"
	"errors"
	"fmt"

	"github.com/AhEhIOhYou/go-message/internal/users"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
)

type Repository struct {
	pool *pgxpool.Pool
}

func NewRepository(pool *pgxpool.Pool) *Repository {
	return &Repository{pool: pool}
}

func (r *Repository) FindProfile(
	ctx context.Context,
	userID string,
) (users.PublicProfile, error) {
	var profile users.PublicProfile

	err := r.pool.QueryRow(ctx, `
		SELECT id::text, username, display_name
		FROM users
		WHERE id = $1::uuid
	`, userID).Scan(
		&profile.ID,
		&profile.Username,
		&profile.DisplayName,
	)

	if errors.Is(err, pgx.ErrNoRows) {
		return users.PublicProfile{}, users.ErrUserNotFound
	}
	if err != nil {
		return users.PublicProfile{}, fmt.Errorf("find public profile: %w", err)
	}

	return profile, nil
}

func (r *Repository) SetUsername(ctx context.Context, userID, username string) error {
	result, err := r.pool.Exec(ctx, `
		UPDATE users
		SET username = $2
		WHERE id = $1::uuid
	`, userID, username)
	if err != nil {
		var pgErr *pgconn.PgError
		if errors.As(err, &pgErr) &&
			pgErr.Code == "23505" &&
			pgErr.ConstraintName == "users_username_unique" {
			return users.ErrUsernameTaken
		}

		return fmt.Errorf("set username: %w", err)
	}

	if result.RowsAffected() == 0 {
		return users.ErrUserNotFound
	}

	return nil
}

func (r *Repository) SearchByUsername(ctx context.Context, username string) ([]users.PublicProfile, error) {
	rows, err := r.pool.Query(ctx, `
		SELECT id::text, username, display_name
		FROM users
		WHERE username LIKE replace($1, '_', '!_') || '%' ESCAPE '!'
		ORDER BY username
		LIMIT 20
	`, username)
	if err != nil {
		return nil, fmt.Errorf("search users: %w", err)
	}
	defer rows.Close()

	items := make([]users.PublicProfile, 0)
	for rows.Next() {
		var profile users.PublicProfile
		if err := rows.Scan(
			&profile.ID,
			&profile.Username,
			&profile.DisplayName,
		); err != nil {
			return nil, fmt.Errorf("scan public profile: %w", err)
		}
		items = append(items, profile)
	}

	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("read public profiles: %w", err)
	}

	return items, nil
}
