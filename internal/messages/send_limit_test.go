package messages

import (
	"testing"
	"time"
)

func TestSendLimiterRefills(t *testing.T) {
	now := time.Unix(1000, 0)
	limit := newSendLimiter(func() time.Time { return now })

	for range sendBurst {
		if wait := limit.take("alice"); wait != 0 {
			t.Fatalf("unexpected wait: %v", wait)
		}
	}

	now = now.Add(100 * time.Millisecond)
	if wait := limit.take("alice"); wait != 150*time.Millisecond {
		t.Fatalf("wait = %v, want 150ms", wait)
	}
	if wait := limit.take("boris"); wait != 0 {
		t.Fatalf("another user is limited: %v", wait)
	}

	now = now.Add(150 * time.Millisecond)
	if wait := limit.take("alice"); wait != 0 {
		t.Fatalf("first refilled attempt was rejected: %v", wait)
	}
	if wait := limit.take("alice"); wait != sendInterval {
		t.Fatalf("wait = %v, want %v", wait, sendInterval)
	}
}
