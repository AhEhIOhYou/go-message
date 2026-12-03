package messages

import (
	"context"
	"errors"
	"strings"
)

var ErrInvalidHistoryQuery = errors.New("invalid history query")

type HistoryQuery struct {
	ChatID string
	Before string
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

	if !chatIDPattern.MatchString(query.ChatID) ||
		(query.Before != "" && !chatIDPattern.MatchString(query.Before)) ||
		query.Limit < 1 ||
		query.Limit > 100 {
		return HistoryPage{}, ErrInvalidHistoryQuery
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
