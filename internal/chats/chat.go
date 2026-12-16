package chats

import (
	"context"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/AhEhIOhYou/go-message/internal/apperr"
	"github.com/AhEhIOhYou/go-message/internal/users"
)

var (
	ErrInvalidTitle = &apperr.Error{
		Kind: apperr.Validation, Code: "validation_error", Field: "title", Message: "title must contain 1-100 characters",
	}
	ErrCreatorNotFound = &apperr.Error{
		Kind: apperr.Unauthorized, Code: "authentication_required", Message: "authentication required",
	}
	ErrInvalidPeer = &apperr.Error{
		Kind: apperr.Validation, Code: "validation_error", Field: "user_id", Message: "invalid chat participant",
	}
	ErrPeerNotFound = &apperr.Error{
		Kind: apperr.NotFound, Code: "user_not_found", Message: "user not found",
	}
)

type Chat struct {
	ID        string
	Kind      string
	Title     string
	CreatedBy string
	CreatedAt time.Time
}

type ChatParticipant struct {
	users.PublicProfile
	Role        string
	JoinedAt    time.Time
	LastReadSeq int64
}

type ChatSummary struct {
	Chat
	MyRole           string
	Peer             *users.PublicProfile
	LastMessage      *MessagePreview
	ActivityAt       time.Time
	LastReadSeq      int64
	UnreadCount      int64
	PeerLastReadSeq  *int64
	Muted            bool
	HasUnreadMention bool
}

type MessagePreview struct {
	ID        string
	AuthorID  string
	Body      string
	CreatedAt time.Time
	Seq       int64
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
	) ([]ChatSummary, error)

	GetOrCreateDirect(
		ctx context.Context,
		creatorID string,
		peerID string,
	) (Chat, error)

	AddMember(
		ctx context.Context,
		actorID, chatID, userID string,
	) error

	RemoveMember(
		ctx context.Context,
		actorID, chatID, userID string,
	) error

	ListMembers(
		ctx context.Context,
		actorID, chatID string,
	) ([]ChatParticipant, error)

	RenameGroup(
		ctx context.Context,
		actorID, chatID, title string,
	) error

	GrantAdmin(
		ctx context.Context,
		actorID, chatID, targetID string,
	) error

	SetMuted(ctx context.Context,
		userID, chatID string, muted bool,
	) error
}

type Service struct {
	repository   Repository
	memberEvents MemberEvents
}

func NewService(
	repository Repository,
	memberEvents MemberEvents,
) *Service {
	return &Service{
		repository:   repository,
		memberEvents: memberEvents,
	}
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
	if !utf8.ValidString(title) {
		return Chat{}, apperr.Invalid(ErrInvalidTitle, "title", "title must contain valid UTF-8")
	}
	if utf8.RuneCountInString(title) < 1 ||
		utf8.RuneCountInString(title) > 100 {
		return Chat{}, ErrInvalidTitle
	}

	return s.repository.CreateGroup(ctx, creatorID, title)
}

func (s *Service) ListMembers(
	ctx context.Context,
	actorID, chatID string,
) ([]ChatParticipant, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}

	actorID = strings.ToLower(actorID)
	chatID = strings.ToLower(strings.TrimSpace(chatID))

	if !userIDPattern.MatchString(actorID) {
		return nil, ErrCreatorNotFound
	}

	if !userIDPattern.MatchString(chatID) {
		return nil, apperr.Invalid(nil, "chat_id", "chat_id must be a UUID")
	}

	return s.repository.ListMembers(ctx, actorID, chatID)
}

func (s *Service) ListForUser(
	ctx context.Context,
	userID string,
) ([]ChatSummary, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}

	if userID == "" {
		return nil, ErrCreatorNotFound
	}

	return s.repository.ListForUser(ctx, userID)
}
