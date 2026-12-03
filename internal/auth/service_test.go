package auth_test

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/AhEhIOhYou/go-message/internal/auth"
)

type hasherFunc func(string) (string, error)

func (f hasherFunc) Hash(password string) (string, error) {
	return f(password)
}

type repositoryFunc func(
	context.Context,
	auth.CreateUserParams,
) (auth.User, error)

func (f repositoryFunc) Create(
	ctx context.Context,
	params auth.CreateUserParams,
) (auth.User, error) {
	return f(ctx, params)
}

func TestRegisterSuccess(t *testing.T) {
	input := auth.RegisterInput{
		Email:       "  IVAN@EXAMPLE.COM ",
		Password:    "  long password phrase  ",
		DisplayName: "  Иван Петров  ",
	}

	wantUser := auth.User{
		ID:          "550e8400-e29b-41d4-a716-446655440000",
		Email:       "ivan@example.com",
		DisplayName: "Иван Петров",
		CreatedAt:   time.Date(2026, 11, 16, 12, 0, 0, 0, time.UTC),
	}

	var receivedPassword string
	var receivedParams auth.CreateUserParams
	var calls []string

	hasher := hasherFunc(func(password string) (string, error) {
		calls = append(calls, "hash")
		receivedPassword = password

		return "test-password-hash", nil
	})

	users := repositoryFunc(func(
		ctx context.Context,
		params auth.CreateUserParams,
	) (auth.User, error) {
		calls = append(calls, "create")
		receivedParams = params

		return wantUser, nil
	})

	service := auth.NewService(users, hasher)

	got, err := service.Register(context.Background(), input)
	if err != nil {
		t.Fatalf("register: %v", err)
	}

	if got != wantUser {
		t.Fatalf("user = %#v, want %#v", got, wantUser)
	}

	if receivedPassword != input.Password {
		t.Fatal("hasher received a changed password")
	}

	wantParams := auth.CreateUserParams{
		Email:        "ivan@example.com",
		PasswordHash: "test-password-hash",
		DisplayName:  "Иван Петров",
	}

	if receivedParams != wantParams {
		t.Fatal("repository received unexpected user parameters")
	}

	if got := strings.Join(calls, ","); got != "hash,create" {
		t.Fatalf("calls = %q, want hash,create", got)
	}
}

func TestRegisterFailures(t *testing.T) {
	hashErr := errors.New("hashing failed")
	storageErr := errors.New("storage unavailable")

	tests := []struct {
		name             string
		invalidInput     bool
		cancelBefore     bool
		cancelDuringHash bool
		hashErr          error
		repositoryErr    error
		wantErr          error
		wantCalls        string
	}{
		{
			name:         "invalid input",
			invalidInput: true,
			wantErr:      auth.ErrInvalidInput,
		},
		{
			name:         "already canceled",
			cancelBefore: true,
			wantErr:      context.Canceled,
		},
		{
			name:      "hashing failed",
			hashErr:   hashErr,
			wantErr:   hashErr,
			wantCalls: "hash",
		},
		{
			name:             "canceled during hashing",
			cancelDuringHash: true,
			wantErr:          context.Canceled,
			wantCalls:        "hash",
		},
		{
			name:          "email taken",
			repositoryErr: auth.ErrEmailTaken,
			wantErr:       auth.ErrEmailTaken,
			wantCalls:     "hash,create",
		},
		{
			name:          "storage unavailable",
			repositoryErr: storageErr,
			wantErr:       storageErr,
			wantCalls:     "hash,create",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			ctx, cancel := context.WithCancel(context.Background())
			defer cancel()

			input := auth.RegisterInput{
				Email:       "ivan@example.com",
				Password:    "long password phrase",
				DisplayName: "Иван",
			}

			if tt.invalidInput {
				input.Email = "invalid"
			}

			if tt.cancelBefore {
				cancel()
			}

			var calls []string

			hasher := hasherFunc(func(string) (string, error) {
				calls = append(calls, "hash")

				if tt.cancelDuringHash {
					cancel()
				}

				return "test-password-hash", tt.hashErr
			})

			users := repositoryFunc(func(
				context.Context,
				auth.CreateUserParams,
			) (auth.User, error) {
				calls = append(calls, "create")

				return auth.User{}, tt.repositoryErr
			})

			service := auth.NewService(users, hasher)

			_, err := service.Register(ctx, input)

			if !errors.Is(err, tt.wantErr) {
				t.Fatalf("error = %v, want cause %v", err, tt.wantErr)
			}

			if got := strings.Join(calls, ","); got != tt.wantCalls {
				t.Fatalf("calls = %q, want %q", got, tt.wantCalls)
			}
		})
	}
}
