package messages

import (
	"context"
	"strings"
	"unicode/utf8"

	"github.com/AhEhIOhYou/go-message/internal/apperr"
)

var ErrInvalidHistoryQuery = &apperr.Error{
	Kind: apperr.Validation, Code: "validation_error", Message: "invalid history query",
}

type HistoryQuery struct {
	ChatID string
	Before string
	Search string
	Limit  int
}

type HistoryPage struct {
	Items      []Message
	NextBefore string
}

func (s *Service) History(
	ctx context.Context,
	userID string,
	query HistoryQuery,
) (HistoryPage, error) {
	if err := ctx.Err(); err != nil {
		return HistoryPage{}, err
	}

	if userID == "" {
		return HistoryPage{}, ErrChatUnavailable
	}

	query.ChatID = strings.ToLower(query.ChatID)
	query.Before = strings.ToLower(query.Before)
	query.Search = strings.TrimSpace(query.Search)

	if !utf8.ValidString(query.Search) {
		return HistoryPage{}, apperr.Invalid(
			ErrInvalidHistoryQuery,
			"q",
			"q must contain valid UTF-8",
		)
	}
	if strings.ContainsRune(query.Search, '\x00') {
		return HistoryPage{}, apperr.Invalid(
			ErrInvalidHistoryQuery,
			"q",
			"q must not contain null characters",
		)
	}
	if utf8.RuneCountInString(query.Search) > 200 {
		return HistoryPage{}, apperr.Invalid(
			ErrInvalidHistoryQuery,
			"q",
			"q must contain at most 200 characters",
		)
	}
	if !uuidPattern.MatchString(query.ChatID) {
		return HistoryPage{}, apperr.Invalid(ErrInvalidHistoryQuery, "chat_id", "chat_id must be a UUID")
	}
	if query.Before != "" && !uuidPattern.MatchString(query.Before) {
		return HistoryPage{}, apperr.Invalid(ErrInvalidHistoryQuery, "before", "before must be a UUID")
	}
	if query.Limit < 1 || query.Limit > 100 {
		return HistoryPage{}, apperr.Invalid(ErrInvalidHistoryQuery, "limit", "limit must be between 1 and 100")
	}

	readQuery := query
	readQuery.Limit++

	items, err := s.repository.History(ctx, userID, readQuery)
	if err != nil {
		return HistoryPage{}, err
	}

	page := HistoryPage{Items: items}

	if len(items) > query.Limit {
		page.Items = items[:query.Limit]
		page.NextBefore = page.Items[len(page.Items)-1].ID
	}

	return page, nil
}
