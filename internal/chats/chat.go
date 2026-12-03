package chats

import (
	"context"
	"errors"
	"strings"
	"time"
	"unicode/utf8"
)

var (
	ErrInvalidTitle    = errors.New("invalid chat title")
	ErrCreatorNotFound = errors.New("chat creator not found")
	ErrInvalidPeer     = errors.New("invalid chat participant")
	ErrPeerNotFound    = errors.New("chat participant not found")
)

type Chat struct {
	ID        string
	Kind      string
	Title     string
	CreatedBy string
	CreatedAt time.Time
}

type ChatParticipant struct {
}

type Repository interface {
	CreateGroup(
		ctx context.Context,
		creatorID string,
		title string,
	) (Chat, error)

	ListForUser(
		ctx context.Context,
		userID string,
	) ([]Chat, error)

	GetOrCreateDirect(
		ctx context.Context,
		creatorID string,
		peerID string,
	) (Chat, error)
}

type Service struct {
	repository Repository
}

func NewService(repository Repository) *Service {
	return &Service{repository: repository}
}

func (s *Service) CreateGroup(
	ctx context.Context,
	creatorID string,
	title string,
) (Chat, error) {
	if err := ctx.Err(); err != nil {
		return Chat{}, err
	}

	if creatorID == "" {
		return Chat{}, ErrCreatorNotFound
	}

	title = strings.TrimSpace(title)
	if !utf8.ValidString(title) ||
		utf8.RuneCountInString(title) < 1 ||
		utf8.RuneCountInString(title) > 100 {
		return Chat{}, ErrInvalidTitle
	}

	return s.repository.CreateGroup(ctx, creatorID, title)
}

func (s *Service) ListForUser(
	ctx context.Context,
	userID string,
) ([]Chat, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}

	if userID == "" {
		return nil, errors.New("user ID is required")
	}

	return s.repository.ListForUser(ctx, userID)
}
