package messages

import (
	"context"
	"strings"

	"github.com/AhEhIOhYou/go-message/internal/apperr"
)

var ErrReadTargetUnavailable = &apperr.Error{
	Kind:    apperr.NotFound,
	Code:    "read_target_not_found",
	Message: "chat or message not found",
}

type ReadState struct {
	ChatID      string
	UserID      string
	LastReadSeq int64
}

func (s *Service) MarkRead(
	ctx context.Context,
	userID, chatID, messageID string,
) (int64, error) {
	if err := ctx.Err(); err != nil {
		return 0, err
	}
	if userID == "" {
		return 0, ErrReadTargetUnavailable
	}

	chatID = strings.ToLower(chatID)
	messageID = strings.ToLower(messageID)

	if !uuidPattern.MatchString(chatID) {
		return 0, apperr.Invalid(nil, "chat_id", "chat_id must be a UUID")
	}
	if !uuidPattern.MatchString(messageID) {
		return 0, apperr.Invalid(nil, "message_id", "message_id must be a UUID")
	}

	seq, err := s.repository.MarkRead(ctx, userID, chatID, messageID)
	if err != nil {
		return 0, err
	}

	s.publisher.ReadUpdated(ReadState{
		ChatID:      chatID,
		UserID:      userID,
		LastReadSeq: seq,
	})

	return seq, nil
}
