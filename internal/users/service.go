package users

import (
	"context"
	"regexp"
	"strings"

	"github.com/AhEhIOhYou/go-message/internal/apperr"
)

var (
	ErrUserNotFound = &apperr.Error{
		Kind:    apperr.NotFound,
		Code:    "user_not_found",
		Message: "user not found",
	}

	ErrUsernameTaken = &apperr.Error{
		Kind:    apperr.Conflict,
		Code:    "username_taken",
		Field:   "username",
		Message: "username already taken",
	}

	usernamePattern = regexp.MustCompile(`^[a-z0-9_]{3,32}$`)
	prefixPattern   = regexp.MustCompile(`^[a-z0-9_]{2,32}$`)
)

type PublicProfile struct {
	ID          string
	Username    *string
	DisplayName string
}

type Repository interface {
	FindProfile(ctx context.Context, userID string) (PublicProfile, error)
	SetUsername(ctx context.Context, userID, username string) error
	SearchByUsername(ctx context.Context, username string) ([]PublicProfile, error)
}

type Service struct {
	repo Repository
}

func NewService(repo Repository) *Service {
	return &Service{repo: repo}
}

func (s *Service) Profile(ctx context.Context, userID string) (PublicProfile, error) {
	return s.repo.FindProfile(ctx, userID)
}

func (s *Service) SetUsername(ctx context.Context, userID, raw string) error {
	username := strings.ToLower(strings.TrimSpace(raw))
	if !usernamePattern.MatchString(username) {
		return apperr.Invalid(
			nil, "username", "username must contain 3-32 letters, digits or underscores",
		)
	}

	return s.repo.SetUsername(ctx, userID, username)
}

func (s *Service) SearchByUsername(ctx context.Context, raw string) ([]PublicProfile, error) {
	username := strings.ToLower(strings.TrimSpace(raw))
	if !prefixPattern.MatchString(username) {
		return nil, apperr.Invalid(
			nil, "q", "q must contain 2-32 letters, digits or underscores",
		)
	}

	return s.repo.SearchByUsername(ctx, username)
}
