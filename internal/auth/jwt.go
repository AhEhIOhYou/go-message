package auth

import (
	"errors"
	"time"

	"github.com/golang-jwt/jwt/v5"
)

var ErrInvalidToken = errors.New("invalid access token")

type JWT struct {
	key []byte
	ttl time.Duration
}

func NewJWT(secret string, ttl time.Duration) (*JWT, error) {
	if len(secret) < 32 {
		return nil, errors.New("JWT_SECRET must contain al least 32 bytes")
	}

	if ttl <= 0 {
		return nil, errors.New("JWT lifetime must be positive")
	}

	return &JWT{
		key: []byte(secret),
		ttl: ttl,
	}, nil
}

func (j *JWT) Issue(userID string) (string, error) {
	if userID == "" {
		return "", errors.New("cannot issue token without user ID")
	}

	now := time.Now()

	claims := jwt.RegisteredClaims{
		Subject:   userID,
		Issuer:    "go-message",
		Audience:  jwt.ClaimStrings{"go-message-api"},
		IssuedAt:  jwt.NewNumericDate(now),
		ExpiresAt: jwt.NewNumericDate(now.Add(j.ttl)),
	}

	token := jwt.NewWithClaims(jwt.SigningMethodHS256, claims)

	return token.SignedString(j.key)
}

func (j *JWT) Parse(raw string) (string, error) {
	if len(raw) > 4096 {
		return "", ErrInvalidToken
	}

	var claims jwt.RegisteredClaims

	token, err := jwt.ParseWithClaims(
		raw,
		&claims,
		func(*jwt.Token) (any, error) {
			return j.key, nil
		},
		jwt.WithValidMethods([]string{"HS256"}),
		jwt.WithIssuer("go-message"),
		jwt.WithAudience("go-message-api"),
		jwt.WithExpirationRequired(),
		jwt.WithIssuedAt(),
	)

	if err != nil || !token.Valid || claims.Subject == "" {
		return "", ErrInvalidToken
	}

	return claims.Subject, nil
}
