package authpostgres_test

import (
	"context"
	"errors"
	"fmt"
	"os"
	"testing"
	"time"

	"github.com/AhEhIOhYou/go-message/internal/auth"
	authpostgres "github.com/AhEhIOhYou/go-message/internal/auth/postgres"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

func beginRepositoryTest(t *testing.T) (context.Context, pgx.Tx) {
	t.Helper()

	databaseURL := os.Getenv("TEST_DATABASE_URL")
	if databaseURL == "" {
		t.Skip("TEST_DATABASE_URL is not set")
	}

	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	t.Cleanup(cancel)

	pool, err := pgxpool.New(ctx, databaseURL)
	if err != nil {
		t.Fatalf("create pool: %v", err)
	}
	t.Cleanup(pool.Close)

	tx, err := pool.Begin(ctx)
	if err != nil {
		t.Fatalf("begin transaction: %v", err)
	}

	t.Cleanup(func() {
		cleanupCtx, cancel := context.WithTimeout(
			context.Background(),
			2*time.Second,
		)
		defer cancel()

		err := tx.Rollback(cleanupCtx)
		if err != nil && !errors.Is(err, pgx.ErrTxClosed) {
			t.Errorf("rollback test transaction: %v", err)
		}
	})

	return ctx, tx
}

func TestUserRepositoryCreate(t *testing.T) {
	ctx, tx := beginRepositoryTest(t)

	repository := authpostgres.NewUserRepository(tx)

	params := auth.CreateUserParams{
		Email: fmt.Sprintf(
			"repository-%d@example.com",
			time.Now().UnixNano(),
		),
		PasswordHash: "test-password-hash",
		DisplayName:  "Иван",
	}

	user, err := repository.Create(ctx, params)
	if err != nil {
		t.Fatalf("create user: %v", err)
	}

	if user.ID == "" {
		t.Fatal("database did not return user ID")
	}

	if user.CreatedAt.IsZero() {
		t.Fatal("database did not return creation time")
	}

	if user.Email != params.Email ||
		user.DisplayName != params.DisplayName {
		t.Fatal("returned user does not match input")
	}

	var storedHash string

	err = tx.QueryRow(
		ctx,
		`SELECT password_hash FROM users WHERE id = $1::uuid`,
		user.ID,
	).Scan(&storedHash)
	if err != nil {
		t.Fatalf("read stored password hash: %v", err)
	}

	if storedHash != params.PasswordHash {
		t.Fatal("stored password hash does not match input")
	}

	_, err = repository.Create(ctx, params)
	if !errors.Is(err, auth.ErrEmailTaken) {
		t.Fatalf("duplicate email error = %v, want ErrEmailTaken", err)
	}
}

func TestUserRepositoryFindCredentialsByEmail(t *testing.T) {
	ctx, tx := beginRepositoryTest(t)
	repository := authpostgres.NewUserRepository(tx)

	params := auth.CreateUserParams{
		Email: fmt.Sprintf(
			"login-%d@example.com",
			time.Now().UnixNano(),
		),
		PasswordHash: "test-password-hash",
		DisplayName:  "Иван",
	}

	created, err := repository.Create(ctx, params)
	if err != nil {
		t.Fatalf("prepare user: %v", err)
	}

	credentials, err := repository.FindCredentialsByEmail(ctx, params.Email)
	if err != nil {
		t.Fatalf("find credentials: %v", err)
	}

	if credentials.User.ID != created.ID ||
		credentials.User.Email != created.Email ||
		credentials.User.DisplayName != created.DisplayName ||
		!credentials.User.CreatedAt.Equal(created.CreatedAt) {
		t.Fatal("returned user does not match created user")
	}

	if credentials.PasswordHash != params.PasswordHash {
		t.Fatal("returned password hash does not match stored hash")
	}

	_, err = repository.FindCredentialsByEmail(
		ctx,
		"missing-"+params.Email,
	)
	if !errors.Is(err, auth.ErrUserNotFound) {
		t.Fatalf("missing user error = %v, want ErrUserNotFound", err)
	}
}
