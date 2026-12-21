package rabbitmq

import (
	"testing"
	"time"
)

func TestPushWait(t *testing.T) {
	now := time.Now()
	for _, tt := range []struct {
		name        string
		publishedAt time.Time
		wait        time.Duration
	}{
		{"fresh", now, pushGracePeriod},
		{"partially elapsed", now.Add(-time.Second), pushGracePeriod - time.Second},
		{"already delayed", now.Add(-10 * time.Second), 0},
		{"older publisher", time.Time{}, pushGracePeriod},
		{"clock skew", now.Add(5 * time.Second), pushGracePeriod},
	} {
		t.Run(tt.name, func(t *testing.T) {
			if got := pushWait(tt.publishedAt, now); got != tt.wait {
				t.Fatalf("pushWait = %v, want %v", got, tt.wait)
			}
		})
	}
}
