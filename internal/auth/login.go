package auth

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"unicode/utf8"

	"github.com/AhEhIOhYou/go-message/internal/apperr"
)

var ErrInvalidCredentials = &apperr.Error{
	Kind: apperr.Unauthorized, Code: "invalid_credentials", Message: "invalid email or password",
}

type LoginInput struct {
	Email    string
	Password string
}

type LoginPasswords interface {
	PasswordHasher
	Verify(password, encodedHash string) (bool, error)
}

type LoginService struct {
	users     CredentialFinder
	passwords LoginPasswords
	dummyHash string
}

func NewLoginService(
	users CredentialFinder,
	passwords LoginPasswords,
) (*LoginService, error) {
	dummyHash, err := passwords.Hash("dummy password for login checks")
	if err != nil {
		return nil, fmt.Errorf("preapre login password check: %w", err)
	}

	return &LoginService{
		users:     users,
		passwords: passwords,
		dummyHash: dummyHash,
	}, nil
}

func (s *LoginService) Authenticate(
	ctx context.Context,
	input LoginInput,
) (User, error) {
	if err := ctx.Err(); err != nil {
		return User{}, fmt.Errorf("authenticate: %w", err)
	}

	email := strings.ToLower(strings.TrimSpace(input.Email))

	if email == "" ||
		!utf8.ValidString(email) ||
		utf8.RuneCountInString(email) > 254 ||
		!utf8.ValidString(input.Password) ||
		len(input.Password) == 0 ||
		len(input.Password) > 1024 {
		return User{}, ErrInvalidCredentials
	}

	credentials, err := s.users.FindCredentialsByEmail(ctx, email)
	missing := errors.Is(err, ErrUserNotFound)

	if err != nil && !missing {
		return User{}, fmt.Errorf("find login credentials: %w", err)
	}

	if err := ctx.Err(); err != nil {
		return User{}, fmt.Errorf("authenticate: %w", err)
	}

	hash := credentials.PasswordHash
	if missing {
		hash = s.dummyHash
	}

	match, err := s.passwords.Verify(input.Password, hash)
	if err != nil {
		return User{}, fmt.Errorf("verify login password: %w", err)
	}

	if err := ctx.Err(); err != nil {
		return User{}, fmt.Errorf("authenticate: %w", err)
	}

	if missing || !match {
		return User{}, ErrInvalidCredentials
	}

	return credentials.User, nil
}
