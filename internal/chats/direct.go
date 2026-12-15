package chats

import (
	"context"
	"regexp"
	"strings"

	"github.com/AhEhIOhYou/go-message/internal/apperr"
)

var userIDPattern = regexp.MustCompile(
	`^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$`,
)

func (s *Service) OpenDirect(
	ctx context.Context,
	creatorID string,
	peerID string,
) (Chat, error) {
	if err := ctx.Err(); err != nil {
		return Chat{}, err
	}

	creatorID = strings.ToLower(creatorID)
	peerID = strings.ToLower(strings.TrimSpace(peerID))

	if !userIDPattern.MatchString(creatorID) {
		return Chat{}, ErrCreatorNotFound
	}

	if !userIDPattern.MatchString(peerID) {
		return Chat{}, apperr.Invalid(ErrInvalidPeer, "user_id", "user_id must be a UUID")
	}
	if creatorID == peerID {
		return Chat{}, apperr.Invalid(ErrInvalidPeer, "user_id", "cannot open a direct chat with yourself")
	}

	return s.repository.GetOrCreateDirect(ctx, creatorID, peerID)
}
