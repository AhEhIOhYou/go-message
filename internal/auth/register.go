package auth

import (
	"net/mail"
	"strings"
	"unicode/utf8"

	"github.com/AhEhIOhYou/go-message/internal/apperr"
)

var ErrInvalidInput = &apperr.Error{
	Kind: apperr.Validation, Code: "validation_error", Message: "invalid registration data",
}

type RegisterInput struct {
	Email       string
	Password    string
	DisplayName string
}

func normalizeAndValidate(input RegisterInput) (RegisterInput, error) {
	input.Email = strings.ToLower(strings.TrimSpace(input.Email))
	input.DisplayName = strings.TrimSpace(input.DisplayName)

	if !utf8.ValidString(input.Email) {
		return RegisterInput{}, apperr.Invalid(ErrInvalidInput, "email", "email must contain valid UTF-8")
	}
	if utf8.RuneCountInString(input.Email) > 254 {
		return RegisterInput{}, apperr.Invalid(ErrInvalidInput, "email", "email must contain at most 254 characters")
	}

	address, err := mail.ParseAddress(input.Email)
	if err != nil || address.Address != input.Email {
		return RegisterInput{}, apperr.Invalid(ErrInvalidInput, "email", "invalid email address")
	}

	if !utf8.ValidString(input.DisplayName) {
		return RegisterInput{}, apperr.Invalid(ErrInvalidInput, "display_name", "display name must contain valid UTF-8")
	}

	nameLength := utf8.RuneCountInString(input.DisplayName)
	if nameLength < 2 || nameLength > 100 {
		return RegisterInput{}, apperr.Invalid(ErrInvalidInput, "display_name", "display name must contain 2-100 characters")
	}

	if !utf8.ValidString(input.Password) {
		return RegisterInput{}, apperr.Invalid(ErrInvalidInput, "password", "password must contain valid UTF-8")
	}

	if utf8.RuneCountInString(input.Password) < 12 {
		return RegisterInput{}, apperr.Invalid(ErrInvalidInput, "password", "password must contain at least 12 characters")
	}
	if len(input.Password) > 1024 {
		return RegisterInput{}, apperr.Invalid(ErrInvalidInput, "password", "password must contain at most 1024 bytes")
	}

	return input, nil
}
