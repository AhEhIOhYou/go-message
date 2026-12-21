package auth

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"time"

	"github.com/AhEhIOhYou/go-message/internal/apperr"
)

var ErrInvalidSession = &apperr.Error{
	Kind: apperr.Unauthorized, Code: "invalid_session", Message: "session has expired",
}

type Refresh struct {
	Token     string
	UserID    string
	ExpiresAt time.Time
}

type SessionRepository interface {
	CreateSession(context.Context, []byte, string, time.Time) error
	RotateSession(context.Context, []byte, []byte) (string, time.Time, error)
	DeleteSession(context.Context, []byte) error
}

type Sessions struct {
	repo SessionRepository
	ttl  time.Duration
}

func NewSessions(repo SessionRepository, ttl time.Duration) *Sessions {
	return &Sessions{repo: repo, ttl: ttl}
}

func (s *Sessions) Start(ctx context.Context, userID string) (Refresh, error) {
	token, hash := newRefreshToken()
	expiresAt := time.Now().Add(s.ttl)
	if err := s.repo.CreateSession(ctx, hash[:], userID, expiresAt); err != nil {
		return Refresh{}, err
	}
	return Refresh{Token: token, UserID: userID, ExpiresAt: expiresAt}, nil
}

func (s *Sessions) Refresh(ctx context.Context, token string) (Refresh, error) {
	previous, ok := HashRefreshToken(token)
	if !ok {
		return Refresh{}, ErrInvalidSession
	}
	next, hash := newRefreshToken()
	userID, expiresAt, err := s.repo.RotateSession(ctx, previous[:], hash[:])
	if err != nil {
		return Refresh{}, err
	}
	return Refresh{Token: next, UserID: userID, ExpiresAt: expiresAt}, nil
}

func (s *Sessions) End(ctx context.Context, token string) error {
	hash, ok := HashRefreshToken(token)
	if !ok {
		return nil
	}
	return s.repo.DeleteSession(ctx, hash[:])
}

func newRefreshToken() (string, [sha256.Size]byte) {
	var secret [32]byte
	rand.Read(secret[:])
	return base64.RawURLEncoding.EncodeToString(secret[:]), sha256.Sum256(secret[:])
}

func HashRefreshToken(token string) ([sha256.Size]byte, bool) {
	var secret [32]byte
	if len(token) != base64.RawURLEncoding.EncodedLen(len(secret)) {
		return [sha256.Size]byte{}, false
	}
	n, err := base64.RawURLEncoding.Strict().Decode(secret[:], []byte(token))
	if err != nil || n != len(secret) {
		return [sha256.Size]byte{}, false
	}
	return sha256.Sum256(secret[:]), true
}
