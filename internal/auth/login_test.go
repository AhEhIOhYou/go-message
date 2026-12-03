package auth_test

import (
	"context"
	"errors"
	"testing"

	"github.com/AhEhIOhYou/go-message/internal/auth"
)

type credentialFinderFunc func(
	context.Context,
	string,
) (auth.UserCredentials, error)

func (f credentialFinderFunc) FindCredentialsByEmail(
	ctx context.Context,
	email string,
) (auth.UserCredentials, error) {
	return f(ctx, email)
}

type loginPasswordsStub struct {
	hashUsed string
}

func (*loginPasswordsStub) Hash(string) (string, error) {
	return "dummy-hash", nil
}

func (s *loginPasswordsStub) Verify(
	password string,
	encodedHash string,
) (bool, error) {
	s.hashUsed = encodedHash

	return true, nil
}

func TestAuthenticateExistingAndMissingUser(t *testing.T) {
	tests := []struct {
		name     string
		findErr  error
		wantHash string
		wantErr  error
	}{
		{
			name:     "existing user",
			wantHash: "stored-user-hash",
		},
		{
			name:     "missing user cannot authenticate",
			findErr:  auth.ErrUserNotFound,
			wantHash: "dummy-hash",
			wantErr:  auth.ErrInvalidCredentials,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			wantUser := auth.User{
				ID:          "user-id",
				Email:       "ivan@example.com",
				DisplayName: "Иван",
			}

			finder := credentialFinderFunc(func(
				ctx context.Context,
				email string,
			) (auth.UserCredentials, error) {
				if email != "ivan@example.com" {
					t.Fatalf("email = %q, want normalized email", email)
				}

				if tt.findErr != nil {
					return auth.UserCredentials{}, tt.findErr
				}

				return auth.UserCredentials{
					User:         wantUser,
					PasswordHash: "stored-user-hash",
				}, nil
			})

			passwords := &loginPasswordsStub{}

			service, err := auth.NewLoginService(finder, passwords)
			if err != nil {
				t.Fatalf("create login service: %v", err)
			}

			got, err := service.Authenticate(
				context.Background(),
				auth.LoginInput{
					Email:    "  IVAN@EXAMPLE.COM ",
					Password: "long password phrase",
				},
			)

			if !errors.Is(err, tt.wantErr) {
				t.Fatalf("error = %v, want %v", err, tt.wantErr)
			}

			if passwords.hashUsed != tt.wantHash {
				t.Fatal("password verification used unexpected hash")
			}

			if tt.wantErr == nil {
				if got != wantUser {
					t.Fatal("returned unexpected user")
				}
			} else if got != (auth.User{}) {
				t.Fatal("authentication failure returned user data")
			}
		})
	}
}
