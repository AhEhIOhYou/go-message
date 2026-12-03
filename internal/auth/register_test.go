package auth

import (
	"errors"
	"strings"
	"testing"
)

func TestNormalizeAndValidate(t *testing.T) {
	valid := RegisterInput{
		Email:       "ivan@example.com",
		Password:    "long password phrase",
		DisplayName: "Иван",
	}

	tests := []struct {
		name    string
		change  func(*RegisterInput)
		wantErr bool
	}{
		{
			name: "valid input",
		},
		{
			name: "email with display name",
			change: func(input *RegisterInput) {
				input.Email = "Ivan <ivan@example.com>"
			},
			wantErr: true,
		},
		{
			name: "invalid email",
			change: func(input *RegisterInput) {
				input.Email = "invalid"
			},
			wantErr: true,
		},
		{
			name: "blank name",
			change: func(input *RegisterInput) {
				input.DisplayName = "   "
			},
			wantErr: true,
		},
		{
			name: "minimum name length",
			change: func(input *RegisterInput) {
				input.DisplayName = "Ян"
			},
		},
		{
			name: "name too long",
			change: func(input *RegisterInput) {
				input.DisplayName = strings.Repeat("я", 101)
			},
			wantErr: true,
		},
		{
			name: "password too short",
			change: func(input *RegisterInput) {
				input.Password = strings.Repeat("я", 11)
			},
			wantErr: true,
		},
		{
			name: "minimum password length",
			change: func(input *RegisterInput) {
				input.Password = strings.Repeat("я", 12)
			},
		},
		{
			name: "maximum password bytes",
			change: func(input *RegisterInput) {
				input.Password = strings.Repeat("я", 512)
			},
		},
		{
			name: "password too large",
			change: func(input *RegisterInput) {
				input.Password = strings.Repeat("я", 513)
			},
			wantErr: true,
		},
		{
			name: "invalid password UTF-8",
			change: func(input *RegisterInput) {
				input.Password = strings.Repeat("a", 12) + "\xff"
			},
			wantErr: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			input := valid
			if tt.change != nil {
				tt.change(&input)
			}

			_, err := normalizeAndValidate(input)

			if tt.wantErr {
				if !errors.Is(err, ErrInvalidInput) {
					t.Fatalf("error = %v, want ErrInvalidInput", err)
				}

				return
			}

			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
		})
	}
}

func TestNormalizeAndValidateNormalization(t *testing.T) {
	input := RegisterInput{
		Email:       "  IVAN@EXAMPLE.COM ",
		Password:    "  long password phrase  ",
		DisplayName: "  Иван Петров  ",
	}
	original := input

	got, err := normalizeAndValidate(input)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if got.Email != "ivan@example.com" {
		t.Fatalf("email = %q, want ivan@example.com", got.Email)
	}

	if got.DisplayName != "Иван Петров" {
		t.Fatalf("display name = %q, want Иван Петров", got.DisplayName)
	}

	if got.Password != original.Password {
		t.Fatal("normalization changed password")
	}

	if input != original {
		t.Fatal("normalization changed original input")
	}
}
