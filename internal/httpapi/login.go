package httpapi

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"mime"
	"net/http"
	"time"

	"github.com/AhEhIOhYou/go-message/internal/auth"
)

type Authenticator interface {
	Authenticate(context.Context, auth.LoginInput) (auth.User, error)
}

type TokenService interface {
	Issue(userID string) (string, error)
	Parse(raw string) (string, error)
}

type loginRequest struct {
	Email    string `json:"email"`
	Password string `json:"password"`
}

type loginResponse struct {
	AccessToken string `json:"access_token"`
	TokenType   string `json:"token_type"`
}

func login(
	logger *slog.Logger,
	service Authenticator,
	tokens TokenService,
) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "no-store")

		mediaType, _, err := mime.ParseMediaType(r.Header.Get("Content-Type"))
		if err != nil || mediaType != "application/json" {
			respondJSON(logger, w, r, http.StatusUnsupportedMediaType,
				errorResponse{
					Error: "Content-Type must be application/json",
				})
			return
		}

		var request loginRequest
		if err := decodeJSON(w, r, &request); err != nil {
			status := http.StatusBadRequest
			message := "invalid JSON body"

			var sizeErr *http.MaxBytesError
			if errors.As(err, &sizeErr) {
				status = http.StatusRequestEntityTooLarge
				message = "request body is too large"
			}

			respondJSON(logger, w, r, status, errorResponse{Error: message})
			return
		}

		ctx, cancel := context.WithTimeout(r.Context(), 5*time.Second)
		defer cancel()

		user, err := service.Authenticate(ctx, auth.LoginInput{
			Email:    request.Email,
			Password: request.Password,
		})

		if err != nil {
			switch {
			case errors.Is(err, auth.ErrInvalidCredentials):
				respondJSON(logger, w, r, http.StatusUnauthorized,
					errorResponse{Error: "invalid email or password"})

			case errors.Is(err, context.Canceled):
				return

			case errors.Is(err, context.DeadlineExceeded):
				respondJSON(logger, w, r, http.StatusServiceUnavailable,
					errorResponse{Error: "login temporarily unavailable"})

			default:
				logLoginError(logger, r, err)
				respondJSON(logger, w, r, http.StatusInternalServerError,
					errorResponse{Error: "internal server error"})
			}

			return
		}

		accessToken, err := tokens.Issue(user.ID)
		if err != nil {
			logLoginError(logger, r, err)
			respondJSON(logger, w, r, http.StatusInternalServerError,
				errorResponse{Error: "internal server error"})
			return
		}

		respondJSON(logger, w, r, http.StatusOK, loginResponse{
			AccessToken: accessToken,
			TokenType:   "Bearer",
		})
	}
}

func logLoginError(logger *slog.Logger, r *http.Request, err error) {
	requestID, _ := requestIDFromContext(r.Context())

	logger.Error("login failed",
		"request_id", requestID,
		"error_type", fmt.Sprintf("%T", err),
	)
}
