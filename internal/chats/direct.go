package chats

import (
	"context"
	"regexp"
	"strings"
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

	if !userIDPattern.MatchString(peerID) || creatorID == peerID {
		return Chat{}, ErrInvalidPeer
	}

	return s.repository.GetOrCreateDirect(ctx, creatorID, peerID)
}
