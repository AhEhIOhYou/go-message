package messages

import (
	"context"
	"errors"
	"regexp"
	"strings"
	"time"
	"unicode/utf8"
)

var (
	ErrInvalidMessage      = errors.New("invalid message")
	ErrChatUnavailable     = errors.New("chat not found or inaccessible")
	ErrIdempotencyConflict = errors.New(
		"client message ID already used with another body",
	)
)

var uuidPattern = regexp.MustCompile(
	`^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$`,
)

type Message struct {
	ID              string
	ChatID          string
	AuthorID        string
	Body            string
	ClientMessageID string
	CreatedAt       time.Time
}

type SendInput struct {
	ClientMessageID string
	Body            string
}

type SendResult struct {
	Message Message
	Created bool
}

type Repository interface {
	Create(
		ctx context.Context,
		authorID string,
		chatID string,
		input SendInput,
	) (SendResult, error)
	History(
		ctx context.Context,
		userID string,
		query HistoryQuery,
	) ([]Message, error)
}

type Publisher interface {
	MessageCreated(Message)
}

type Service struct {
	repository Repository
	publisher  Publisher
}

func NewService(
	repository Repository,
	publisher Publisher,
) *Service {
	return &Service{
		repository: repository,
		publisher:  publisher,
	}
}

func (s *Service) Send(
	ctx context.Context,
	authorID string,
	chatID string,
	input SendInput,
) (SendResult, error) {
	if err := ctx.Err(); err != nil {
		return SendResult{}, err
	}

	chatID = strings.ToLower(chatID)
	input.ClientMessageID = strings.ToLower(input.ClientMessageID)

	if authorID == "" {
		return SendResult{}, ErrChatUnavailable
	}

	if !uuidPattern.MatchString(chatID) ||
		!uuidPattern.MatchString(input.ClientMessageID) ||
		!utf8.ValidString(input.Body) ||
		strings.TrimSpace(input.Body) == "" ||
		utf8.RuneCountInString(input.Body) > 4000 {
		return SendResult{}, ErrInvalidMessage
	}

	result, err := s.repository.Create(
		ctx,
		authorID,
		chatID,
		input,
	)
	if err != nil {
		return SendResult{}, err
	}

	if result.Created {
		s.publisher.MessageCreated(result.Message)
	}

	return result, nil
}
