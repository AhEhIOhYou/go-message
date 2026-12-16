package chats

import (
	"context"
	"strings"
	"unicode/utf8"

	"github.com/AhEhIOhYou/go-message/internal/apperr"
)

var ErrChatNotFound = &apperr.Error{
	Kind:    apperr.NotFound,
	Code:    "chat_not_found",
	Message: "chat not found",
}

func (s *Service) RenameGroup(
	ctx context.Context,
	actorID, chatID, title string,
) error {
	if err := ctx.Err(); err != nil {
		return err
	}

	actorID = strings.ToLower(actorID)
	chatID = strings.ToLower(strings.TrimSpace(chatID))

	if !userIDPattern.MatchString(actorID) {
		return ErrCreatorNotFound
	}
	if !userIDPattern.MatchString(chatID) {
		return apperr.Invalid(nil, "chat_id", "chat_id must be a UUID")
	}

	title, err := normalizeTitle(title)
	if err != nil {
		return err
	}

	return s.repository.RenameGroup(ctx, actorID, chatID, title)
}

func (s *Service) GrantAdmin(
	ctx context.Context,
	actorID, chatID, targetID string,
) error {
	if err := ctx.Err(); err != nil {
		return err
	}

	actorID = strings.ToLower(actorID)
	chatID = strings.ToLower(strings.TrimSpace(chatID))
	targetID = strings.ToLower(strings.TrimSpace(targetID))

	if !userIDPattern.MatchString(actorID) {
		return ErrCreatorNotFound
	}
	if !userIDPattern.MatchString(chatID) {
		return apperr.Invalid(nil, "chat_id", "chat_id must be a UUID")
	}
	if !userIDPattern.MatchString(targetID) {
		return apperr.Invalid(nil, "user_id", "user_id must be a UUID")
	}

	return s.repository.GrantAdmin(ctx, actorID, chatID, targetID)
}

func normalizeTitle(raw string) (string, error) {
	title := strings.TrimSpace(raw)
	if !utf8.ValidString(title) || strings.ContainsRune(title, '\x00') {
		return "", apperr.Invalid(ErrInvalidTitle, "title", "invalid title text")
	}

	length := utf8.RuneCountInString(title)
	if length < 1 || length > 100 {
		return "", ErrInvalidTitle
	}

	return title, nil
}

func (s *Service) SetMuted(ctx context.Context, userID, chatID string, muted bool) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	if userID == "" {
		return ErrCreatorNotFound
	}

	chatID = strings.ToLower(chatID)
	if !userIDPattern.MatchString(chatID) {
		return apperr.Invalid(nil, "chat_id", "chat_id must be a UUID")
	}

	return s.repository.SetMuted(ctx, userID, chatID, muted)
}
