package notifications

import (
	"context"
	"crypto/ecdh"
	"encoding/base64"
	"errors"
	"net/url"
	"strings"

	"github.com/AhEhIOhYou/go-message/internal/apperr"
	"github.com/AhEhIOhYou/go-message/internal/auth"
)

type Subscription struct {
	Endpoint string
	P256DH   string
	Auth     string
}

type Repository interface {
	Save(
		ctx context.Context,
		userID string,
		sessionHash []byte,
		subscription Subscription,
	) error

	Remove(
		ctx context.Context,
		userID string,
		sessionHash []byte,
		endpoint string,
	) error
}

type Service struct {
	repo      Repository
	publicKey string
}

func NewService(repo Repository, publicKey string) (*Service, error) {
	if !validPublicKey(publicKey) {
		return nil, errors.New("invalid push public key")
	}

	return &Service{
		repo:      repo,
		publicKey: publicKey,
	}, nil
}

func (s *Service) PublicKey() string {
	return s.publicKey
}

func (s *Service) Subscribe(
	ctx context.Context,
	userID, refreshToken string,
	input Subscription,
) error {
	hash, ok := auth.HashRefreshToken(refreshToken)
	if !ok {
		return auth.ErrInvalidSession
	}

	if !validEndpoint(input.Endpoint) {
		return apperr.Invalid(nil, "endpoint", "invalid push endpoint")
	}

	if !validPublicKey(input.P256DH) {
		return apperr.Invalid(nil, "p256dh", "invalid encryption key")
	}

	secret, err := base64.RawURLEncoding.DecodeString(input.Auth)
	if err != nil || len(secret) != 16 {
		return apperr.Invalid(nil, "auth", "invalid auth key")
	}

	return s.repo.Save(ctx, userID, hash[:], input)
}

func (s *Service) Unsubscribe(
	ctx context.Context,
	userID, refreshToken, endpoint string,
) error {
	hash, ok := auth.HashRefreshToken(refreshToken)
	if !ok {
		return auth.ErrInvalidSession
	}

	if !validEndpoint(endpoint) {
		return apperr.Invalid(nil, "endpoint", "invalid push endpoint")
	}

	return s.repo.Remove(ctx, userID, hash[:], endpoint)
}

func validPublicKey(encoded string) bool {
	raw, err := base64.RawURLEncoding.DecodeString(encoded)
	if err != nil {
		return false
	}

	_, err = ecdh.P256().NewPublicKey(raw)
	return err == nil
}

func validEndpoint(raw string) bool {
	if len(raw) > 2048 {
		return false
	}

	u, err := url.Parse(raw)
	if err != nil || u.Scheme != "https" ||
		u.User != nil || u.Fragment != "" ||
		u.Path == "" {
		return false
	}

	if port := u.Port(); port != "" && port != "443" {
		return false
	}

	host := strings.ToLower(u.Hostname())

	return strings.HasSuffix(host, ".push.apple.com") ||
		host == "fcm.googleapis.com" ||
		host == "updates.push.services.mozilla.com"
}
