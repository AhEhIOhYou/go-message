package auth_test

import (
	"errors"
	"strings"
	"testing"

	"github.com/AhEhIOhYou/go-message/internal/auth"
)

func TestArgon2idHasherUsesRandomSalt(t *testing.T) {
	hasher := auth.Argon2idHasher{}
	password := "long password phrase"

	first, err := hasher.Hash(password)
	if err != nil {
		t.Fatalf("first hash: %v", err)
	}

	second, err := hasher.Hash(password)
	if err != nil {
		t.Fatalf("second hash: %v", err)
	}

	if first == "" || second == "" {
		t.Fatal("hasher returned an empty result")
	}

	if first == second {
		t.Fatal("repeated hashing produced identical results")
	}
}

func TestArgon2idHasherVerify(t *testing.T) {
	hasher := auth.Argon2idHasher{}
	password := "  long password phrase  "

	encodedHash, err := hasher.Hash(password)
	if err != nil {
		t.Fatalf("hash password: %v", err)
	}

	tests := []struct {
		name     string
		password string
		want     bool
	}{
		{
			name:     "correct password",
			password: password,
			want:     true,
		},
		{
			name:     "wrong password",
			password: "another password phrase",
		},
		{
			name:     "spaces are significant",
			password: "long password phrase",
		},
		{
			name:     "empty password",
			password: "",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := hasher.Verify(tt.password, encodedHash)
			if err != nil {
				t.Fatalf("verify password: %v", err)
			}

			if got != tt.want {
				t.Fatalf("match = %v, want %v", got, tt.want)
			}
		})
	}
}

func TestArgon2idHasherVerifyRejectsInvalidHash(t *testing.T) {
	hasher := auth.Argon2idHasher{}

	validHash, err := hasher.Hash("long password phrase")
	if err != nil {
		t.Fatalf("hash password: %v", err)
	}

	replacePart := func(index int, value string) string {
		parts := strings.Split(validHash, "$")
		parts[index] = value

		return strings.Join(parts, "$")
	}

	tests := []struct {
		name string
		hash string
	}{
		{
			name: "empty hash",
		},
		{
			name: "oversized hash",
			hash: strings.Repeat("x", 257),
		},
		{
			name: "unsupported algorithm",
			hash: replacePart(1, "argon2i"),
		},
		{
			name: "unsupported version",
			hash: replacePart(2, "v=999"),
		},
		{
			name: "excessive memory",
			hash: replacePart(3, "m=999999999,t=3,p=4"),
		},
		{
			name: "invalid salt encoding",
			hash: replacePart(4, "!!!"),
		},
		{
			name: "wrong key length",
			hash: replacePart(5, "AA"),
		},
		{
			name: "extra component",
			hash: validHash + "$extra",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			match, err := hasher.Verify("long password phrase", tt.hash)

			if !errors.Is(err, auth.ErrInvalidPasswordHash) {
				t.Fatalf("error = %v, want ErrInvalidPasswordHash", err)
			}

			if match {
				t.Fatal("invalid hash matched password")
			}
		})
	}
}
