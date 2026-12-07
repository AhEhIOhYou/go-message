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
	ErrInvalidMessage  = errors.New("invalid message")
	ErrChatUnavailable = errors.New("chat not found or inaccessible")
)

var chatIDPattern = regexp.MustCompile(
	`^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$`,
)

type Message struct {
	ID        string
	ChatID    string
	AuthorID  string
	Body      string
	CreatedAt time.Time
}

type Repository interface {
	Create(
		ctx context.Context,
		authorID string,
		chatID string,
		body string,
	) (Message, error)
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
	body string,
) (Message, error) {
	if err := ctx.Err(); err != nil {
		return Message{}, err
	}

	chatID = strings.ToLower(chatID)

	if authorID == "" {
		return Message{}, ErrChatUnavailable
	}

	if !chatIDPattern.MatchString(chatID) ||
		!utf8.ValidString(body) ||
		strings.TrimSpace(body) == "" ||
		utf8.RuneCountInString(body) > 4000 {
		return Message{}, ErrInvalidMessage
	}

	message, err := s.repository.Create(ctx, authorID, chatID, body)
	if err != nil {
		return Message{}, err
	}

	s.publisher.MessageCreated(message)

	return message, nil
}
