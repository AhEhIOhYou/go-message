package authpostgres

import (
	"context"
	"errors"
	"fmt"

	"github.com/AhEhIOhYou/go-message/internal/auth"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
)

type QueryRower interface {
	QueryRow(
		ctx context.Context,
		sql string,
		args ...any,
	) pgx.Row
}

type UserRepository struct {
	db QueryRower
}

var _ auth.UserRepository = (*UserRepository)(nil)
var _ auth.CredentialFinder = (*UserRepository)(nil)

func NewUserRepository(db QueryRower) *UserRepository {
	return &UserRepository{
		db: db,
	}
}

func (r *UserRepository) Create(
	ctx context.Context,
	params auth.CreateUserParams,
) (auth.User, error) {
	const query = `
		INSERT INTO users (email, password_hash, display_name)
		VALUES ($1, $2, $3)
		RETURNING id::text, email, display_name, created_at
	`

	var user auth.User

	err := r.db.QueryRow(
		ctx,
		query,
		params.Email,
		params.PasswordHash,
		params.DisplayName,
	).Scan(
		&user.ID,
		&user.Email,
		&user.DisplayName,
		&user.CreatedAt,
	)

	if err != nil {
		var pgErr *pgconn.PgError

		if errors.As(err, &pgErr) &&
			pgErr.Code == "23505" &&
			pgErr.ConstraintName == "users_email_unique" {
			return auth.User{}, auth.ErrEmailTaken
		}

		return auth.User{}, fmt.Errorf("insert user: %w", err)
	}

	return user, nil
}

func (r *UserRepository) FindCredentialsByEmail(
	ctx context.Context,
	email string,
) (auth.UserCredentials, error) {
	const query = `
		SELECT id::text, email, display_name, created_at, password_hash
		FROM users
		WHERE email = $1
	`

	var credentials auth.UserCredentials

	err := r.db.QueryRow(ctx, query, email).Scan(
		&credentials.User.ID,
		&credentials.User.Email,
		&credentials.User.DisplayName,
		&credentials.User.CreatedAt,
		&credentials.PasswordHash,
	)

	if errors.Is(err, pgx.ErrNoRows) {
		return auth.UserCredentials{}, auth.ErrUserNotFound
	}

	if err != nil {
		return auth.UserCredentials{}, fmt.Errorf(
			"find user credentials: %w",
			err,
		)
	}

	return credentials, nil
}
