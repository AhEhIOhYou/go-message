package messages

import (
	"sync"
	"time"
)

const (
	sendBurst      = 8
	sendInterval   = 250 * time.Millisecond
	sendCapacity   = sendBurst * sendInterval
	sendBucketIdle = time.Minute
)

type sendBucket struct {
	credit    time.Duration
	updatedAt time.Time
}

type sendLimiter struct {
	mu        sync.Mutex
	buckets   map[string]sendBucket
	lastSweep time.Time
	now       func() time.Time
}

func newSendLimiter(now func() time.Time) *sendLimiter {
	return &sendLimiter{
		buckets: make(map[string]sendBucket),
		now:     now,
	}
}

func (l *sendLimiter) take(userID string) time.Duration {
	l.mu.Lock()
	defer l.mu.Unlock()

	now := l.now()
	if now.Sub(l.lastSweep) >= sendBucketIdle {
		for id, bucket := range l.buckets {
			if now.Sub(bucket.updatedAt) >= sendBucketIdle {
				delete(l.buckets, id)
			}
		}
		l.lastSweep = now
	}

	bucket, exists := l.buckets[userID]
	if !exists {
		bucket.credit = sendCapacity
	} else {
		elapsed := now.Sub(bucket.updatedAt)
		bucket.credit += min(elapsed, sendCapacity-bucket.credit)
	}
	bucket.updatedAt = now

	wait := max(0, sendInterval-bucket.credit)
	if wait == 0 {
		bucket.credit -= sendInterval
	}
	l.buckets[userID] = bucket

	return wait
}
