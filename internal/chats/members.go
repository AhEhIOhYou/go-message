package chats

import (
	"context"
	"strings"

	"github.com/AhEhIOhYou/go-message/internal/apperr"
)

var (
	ErrGroupUnavailable = &apperr.Error{
		Kind:    apperr.NotFound,
		Code:    "chat_not_found",
		Message: "chat not found",
	}

	ErrGroupRequired = &apperr.Error{
		Kind:    apperr.Validation,
		Code:    "group_required",
		Message: "membership can only be changed in group chats",
	}

	ErrAdminRequired = &apperr.Error{
		Kind:    apperr.Forbidden,
		Code:    "admin_required",
		Message: "only an administrator can change group members",
	}

	ErrLastAdmin = &apperr.Error{
		Kind:    apperr.Conflict,
		Code:    "last_admin",
		Message: "cannot remove the last administrator",
	}

	ErrMemberNotFound = &apperr.Error{
		Kind:    apperr.NotFound,
		Code:    "member_not_found",
		Message: "user is not a member of this group",
	}
)

type MemberEvents interface {
	MemberRemoved(chatID, userID string)
}

func (s *Service) AddMember(
	ctx context.Context,
	actorID, chatID, userID string,
) error {
	return s.changeMember(ctx, actorID, chatID, userID, false)
}

func (s *Service) RemoveMember(
	ctx context.Context,
	actorID, chatID, userID string,
) error {
	return s.changeMember(ctx, actorID, chatID, userID, true)
}

func (s *Service) changeMember(
	ctx context.Context,
	actorID, chatID, userID string,
	remove bool,
) error {
	if err := ctx.Err(); err != nil {
		return err
	}

	actorID = strings.ToLower(actorID)
	chatID = strings.ToLower(strings.TrimSpace(chatID))
	userID = strings.ToLower(strings.TrimSpace(userID))

	if !userIDPattern.MatchString(actorID) {
		return ErrCreatorNotFound
	}

	if !userIDPattern.MatchString(chatID) {
		return apperr.Invalid(nil, "chat_id", "chat_id must be a UUID")
	}

	if !userIDPattern.MatchString(userID) {
		return apperr.Invalid(nil, "user_id", "user_id must be a UUID")
	}

	if !remove {
		return s.repository.AddMember(ctx, actorID, chatID, userID)
	}

	if err := s.repository.RemoveMember(
		ctx,
		actorID,
		chatID,
		userID,
	); err != nil {
		return err
	}

	s.memberEvents.MemberRemoved(chatID, userID)

	return nil

}
