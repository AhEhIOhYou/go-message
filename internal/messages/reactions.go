package messages

import (
	"context"
	"strings"

	"github.com/AhEhIOhYou/go-message/internal/apperr"
)

type Reaction struct {
	Kind    string
	UserIDs []string
}

type ReactionResult struct {
	Message Message
	Changed bool
}

func (s *Service) SetReaction(
	ctx context.Context,
	actorID, chatID, messageID, kind string,
	active bool,
) (Message, error) {
	chatID = strings.ToLower(chatID)
	messageID = strings.ToLower(messageID)
	if err := validateChangeTarget(ctx, actorID, chatID, messageID); err != nil {
		return Message{}, err
	}

	switch kind {
	case "like", "laugh", "heart", "wow", "sad", "angry":
	default:
		return Message{}, apperr.Invalid(nil, "reaction", "unsupported reaction type")
	}

	result, err := s.repository.SetReaction(ctx, actorID, chatID, messageID, kind, active)
	if err != nil {
		return Message{}, err
	}
	if result.Changed {
		s.publisher.MessageUpdated(result.Message)
	}

	return result.Message, nil
}
