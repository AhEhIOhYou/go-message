package notifications

import (
	"context"
	"time"
)

type Target struct {
	Subscription
	SessionID string
	UpdatedAt time.Time
	Body      string
}

type DeliveryRepository interface {
	Targets(
		ctx context.Context,
		chatID string,
		messageID string,
		endpoint string,
	) ([]Target, error)

	RemoveExpired(ctx context.Context, target Target) error
}
