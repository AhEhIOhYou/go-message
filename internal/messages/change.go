package messages

import (
	"context"
	"strings"

	"github.com/AhEhIOhYou/go-message/internal/apperr"
)

var ErrMessageUnavailable = &apperr.Error{
	Kind:    apperr.NotFound,
	Code:    "message_not_found",
	Message: "message not found",
}

func (s *Service) Edit(
	ctx context.Context,
	actorID, chatID, messageID, body string,
) (Message, error) {
	chatID = strings.ToLower(chatID)
	messageID = strings.ToLower(messageID)
	if err := validateChangeTarget(ctx, actorID, chatID, messageID); err != nil {
		return Message{}, err
	}
	if err := validateBody(body); err != nil {
		return Message{}, err
	}

	message, err := s.repository.Edit(ctx, actorID, chatID, messageID, body)
	if err != nil {
		return Message{}, err
	}
	s.publisher.MessageUpdated(message)

	return message, nil
}

func (s *Service) Delete(ctx context.Context, actorID, chatID, messageID string) error {
	chatID = strings.ToLower(chatID)
	messageID = strings.ToLower(messageID)
	if err := validateChangeTarget(ctx, actorID, chatID, messageID); err != nil {
		return err
	}

	message, err := s.repository.Delete(ctx, actorID, chatID, messageID)
	if err != nil {
		return err
	}
	s.publisher.MessageUpdated(message)

	return nil
}

func validateChangeTarget(ctx context.Context, actorID, chatID, messageID string) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	if actorID == "" {
		return ErrMessageUnavailable
	}
	if !uuidPattern.MatchString(chatID) {
		return apperr.Invalid(ErrInvalidMessage, "chat_id", "chat_id must be a UUID")
	}
	if !uuidPattern.MatchString(messageID) {
		return apperr.Invalid(ErrInvalidMessage, "message_id", "message_id must be a UUID")
	}
	return nil
}
