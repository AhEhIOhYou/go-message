package auth

import (
	"context"
	"errors"
	"time"

	"github.com/AhEhIOhYou/go-message/internal/apperr"
)

var ErrEmailTaken = &apperr.Error{
	Kind: apperr.Conflict, Code: "email_taken", Message: "email already taken",
}
var ErrUserNotFound = errors.New("user not found")

type User struct {
	ID          string
	Email       string
	DisplayName string
	CreatedAt   time.Time
}

type CreateUserParams struct {
	Email        string
	PasswordHash string
	DisplayName  string
}

type UserRepository interface {
	Create(ctx context.Context, params CreateUserParams) (User, error)
}

type UserCredentials struct {
	User         User
	PasswordHash string
}

type CredentialFinder interface {
	FindCredentialsByEmail(ctx context.Context, email string) (UserCredentials, error)
}
