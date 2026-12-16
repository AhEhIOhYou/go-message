package messages

import (
	"context"
	"regexp"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/AhEhIOhYou/go-message/internal/apperr"
	"github.com/AhEhIOhYou/go-message/internal/attachments"
)

var (
	ErrInvalidMessage = &apperr.Error{
		Kind: apperr.Validation, Code: "validation_error", Message: "invalid message",
	}
	ErrChatUnavailable = &apperr.Error{
		Kind: apperr.NotFound, Code: "chat_not_found", Message: "chat not found",
	}
	ErrIdempotencyConflict = &apperr.Error{
		Kind: apperr.Conflict, Code: "idempotency_conflict", Field: "client_message_id",
		Message: "client_message_id already used with another body",
	}
)

var uuidPattern = regexp.MustCompile(
	`^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$`,
)

type Message struct {
	ID               string
	ChatID           string
	AuthorID         string
	Body             string
	ClientMessageID  string
	CreatedAt        time.Time
	EditedAt         *time.Time
	DeletedAt        *time.Time
	Version          int64
	Seq              int64
	Reply            *ReplyPreview
	MentionedUserIDs []string
	Reactions        []Reaction
	Attachments      []attachments.File
}

type ReplyPreview struct {
	ID      string `json:"id"`
	Body    string `json:"body"`
	Deleted bool   `json:"deleted"`
	Version int64  `json:"version"`
}

type SendInput struct {
	ClientMessageID string
	Body            string
	ReplyTo         string
	AttachmentIDs   []string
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

	MarkRead(
		ctx context.Context,
		userID, chatID, messageID string,
	) (int64, error)

	Edit(
		ctx context.Context,
		actorID, chatID, messageID, body string,
	) (Message, error)

	Delete(ctx context.Context,
		actorID, chatID, messageID string,
	) (Message, error)

	SetReaction(ctx context.Context, actorID, chatID, messageID, kind string, active bool) (ReactionResult, error)
}

type Publisher interface {
	MessageCreated(Message)
	ReadUpdated(ReadState)
	MessageUpdated(Message)
}

type Service struct {
	repository Repository
	publisher  Publisher
	sendLimit  *sendLimiter
}

func NewService(
	repository Repository,
	publisher Publisher,
) *Service {
	return &Service{
		repository: repository,
		publisher:  publisher,
		sendLimit:  newSendLimiter(time.Now),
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
	input.ReplyTo = strings.ToLower(input.ReplyTo)

	if authorID == "" {
		return SendResult{}, ErrChatUnavailable
	}

	if !uuidPattern.MatchString(chatID) {
		return SendResult{}, apperr.Invalid(ErrInvalidMessage, "chat_id", "chat_id must be a UUID")
	}
	if !uuidPattern.MatchString(input.ClientMessageID) {
		return SendResult{}, apperr.Invalid(ErrInvalidMessage, "client_message_id", "client_message_id must be a UUID")
	}
	if input.ReplyTo != "" && !uuidPattern.MatchString(input.ReplyTo) {
		return SendResult{}, apperr.Invalid(
			ErrInvalidMessage, "reply_to", "reply_to must be a UUID",
		)
	}

	var err error
	input.AttachmentIDs, err = normalizeAttachmentIDs(input.AttachmentIDs)
	if err != nil {
		return SendResult{}, err
	}
	if len(input.AttachmentIDs) > 0 && strings.TrimSpace(input.Body) == "" {
		input.Body = ""
	} else if err := validateBody(input.Body); err != nil {
		return SendResult{}, err
	}

	if wait := s.sendLimit.take(strings.ToLower(authorID)); wait > 0 {
		return SendResult{}, &apperr.Error{
			Kind:              apperr.RateLimited,
			Code:              "send_rate_limited",
			Message:           "too many messages",
			RetryAfterSeconds: int((wait + time.Second - 1) / time.Second),
		}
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

func validateBody(body string) error {
	if !utf8.ValidString(body) {
		return apperr.Invalid(ErrInvalidMessage, "body", "message body must contain valid UTF-8")
	}
	if strings.ContainsRune(body, '\x00') {
		return apperr.Invalid(ErrInvalidMessage, "body", "message body must not contain null characters")
	}
	if strings.TrimSpace(body) == "" {
		return apperr.Invalid(ErrInvalidMessage, "body", "message body must not be blank")
	}
	if utf8.RuneCountInString(body) > 4000 {
		return apperr.Invalid(ErrInvalidMessage, "body", "message body must contain at most 4000 characters")
	}
	return nil
}

func normalizeAttachmentIDs(ids []string) ([]string, error) {
	if len(ids) > 4 {
		return nil, apperr.Invalid(
			ErrInvalidMessage, "attachment_ids", "at most four attachments are allowed",
		)
	}

	result := make([]string, 0, len(ids))
	for _, id := range ids {
		id = strings.ToLower(id)
		if !uuidPattern.MatchString(id) || slices.Contains(result, id) {
			return nil, apperr.Invalid(
				ErrInvalidMessage, "attachment_ids", "attachment IDs must be unique UUIDs",
			)
		}
		result = append(result, id)
	}
	return result, nil
}
