package auth

import (
	"crypto/rand"
	"crypto/subtle"
	"encoding/base64"
	"errors"
	"fmt"
	"strings"

	"golang.org/x/crypto/argon2"
)

const (
	argonMemory      = 64 * 1024
	argonIterations  = 3
	argonParallelism = 4
	argonSaltLength  = 16
	argonKeyLength   = 32
)

type Argon2idHasher struct{}

var ErrInvalidPasswordHash = errors.New("invalid password hash")

func (Argon2idHasher) Hash(password string) (string, error) {

	salt := make([]byte, argonSaltLength)
	if _, err := rand.Read(salt); err != nil {
		return "", fmt.Errorf("generate password salt: %w", err)
	}

	key := argon2.IDKey(
		[]byte(password),
		salt,
		argonIterations,
		argonMemory,
		argonParallelism,
		argonKeyLength,
	)

	encoding := base64.RawStdEncoding

	return fmt.Sprintf(
		"$argon2id$v=%d$m=%d,t=%d,p=%d$%s$%s",
		argon2.Version,
		argonMemory,
		argonIterations,
		argonParallelism,
		encoding.EncodeToString(salt),
		encoding.EncodeToString(key),
	), nil
}

func (Argon2idHasher) Verify(password, encodedHash string) (bool, error) {
	if len(encodedHash) > 256 {
		return false, ErrInvalidPasswordHash
	}

	parts := strings.Split(encodedHash, "$")
	if len(parts) != 6 ||
		parts[0] != "" ||
		parts[1] != "argon2id" {
		return false, ErrInvalidPasswordHash
	}

	wantVersion := fmt.Sprintf("v=%d", argon2.Version)
	wantParams := fmt.Sprintf(
		"m=%d,t=%d,p=%d",
		argonMemory,
		argonIterations,
		argonParallelism,
	)

	if parts[2] != wantVersion || parts[3] != wantParams {
		return false, fmt.Errorf(
			"%w: unsupported version or parameters",
			ErrInvalidPasswordHash,
		)
	}

	encoding := base64.RawStdEncoding.Strict()

	salt, err := encoding.DecodeString(parts[4])
	if err != nil ||
		len(salt) != argonSaltLength ||
		encoding.EncodeToString(salt) != parts[4] {
		return false, ErrInvalidPasswordHash
	}

	expectedKey, err := encoding.DecodeString(parts[5])
	if err != nil ||
		len(expectedKey) != argonKeyLength ||
		encoding.EncodeToString(expectedKey) != parts[5] {
		return false, ErrInvalidPasswordHash
	}

	if len(password) > 1024 {
		return false, nil
	}

	actualKey := argon2.IDKey(
		[]byte(password),
		salt,
		argonIterations,
		argonMemory,
		argonParallelism,
		argonKeyLength,
	)

	return subtle.ConstantTimeCompare(actualKey, expectedKey) == 1, nil
}
