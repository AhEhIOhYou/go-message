package auth

import (
	"context"
	"fmt"
)

type PasswordHasher interface {
	Hash(password string) (string, error)
}

type Service struct {
	users  UserRepository
	hasher PasswordHasher
}

func NewService(users UserRepository, hasher PasswordHasher) *Service {
	return &Service{
		users:  users,
		hasher: hasher,
	}
}

func (s *Service) Register(ctx context.Context, input RegisterInput) (User, error) {
	if err := ctx.Err(); err != nil {
		return User{}, fmt.Errorf("register user: %w", err)
	}

	normalized, err := normalizeAndValidate(input)
	if err != nil {
		return User{}, fmt.Errorf("validate registration: %w", err)
	}

	passwordHash, err := s.hasher.Hash(normalized.Password)
	if err != nil {
		return User{}, fmt.Errorf("hash password: %w", err)
	}

	if err := ctx.Err(); err != nil {
		return User{}, fmt.Errorf("register user: %w", err)
	}

	user, err := s.users.Create(ctx, CreateUserParams{
		Email:        normalized.Email,
		PasswordHash: passwordHash,
		DisplayName:  normalized.DisplayName,
	})
	if err != nil {
		return User{}, fmt.Errorf("create user: %w", err)
	}

	return user, nil
}
