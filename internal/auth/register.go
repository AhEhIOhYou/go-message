package auth

import (
	"errors"
	"fmt"
	"net/mail"
	"strings"
	"unicode/utf8"
)

var ErrInvalidInput = errors.New("invalid input")

type RegisterInput struct {
	Email       string
	Password    string
	DisplayName string
}

func normalizeAndValidate(input RegisterInput) (RegisterInput, error) {
	input.Email = strings.ToLower(strings.TrimSpace(input.Email))
	input.DisplayName = strings.TrimSpace(input.DisplayName)

	if !utf8.ValidString(input.Email) ||
		utf8.RuneCountInString(input.Email) > 254 {
		return RegisterInput{}, fmt.Errorf("%w: invalid email length or encoding", ErrInvalidInput)
	}

	address, err := mail.ParseAddress(input.Email)
	if err != nil || address.Address != input.Email {
		return RegisterInput{}, fmt.Errorf("%w: invalid email", ErrInvalidInput)
	}

	if !utf8.ValidString(input.DisplayName) {
		return RegisterInput{}, fmt.Errorf("%w: invalid display name encoding", ErrInvalidInput)
	}

	nameLength := utf8.RuneCountInString(input.DisplayName)
	if nameLength < 2 || nameLength > 100 {
		return RegisterInput{}, fmt.Errorf("%w: display name must contain 2-100 characters", ErrInvalidInput)
	}

	if !utf8.ValidString(input.Password) {
		return RegisterInput{}, fmt.Errorf("%w: invalid password encoding", ErrInvalidInput)
	}

	if utf8.RuneCountInString(input.Password) < 12 ||
		len(input.Password) > 1024 {
		return RegisterInput{}, fmt.Errorf("%w: password must contain at least 12 characters and at most 1024 bytes", ErrInvalidInput)
	}

	return input, nil
}
