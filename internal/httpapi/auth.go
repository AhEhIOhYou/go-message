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

type Registrar interface {
	Register(context.Context, auth.RegisterInput) (auth.User, error)
}

type registerRequest struct {
	Email       string `json:"email"`
	Password    string `json:"password"`
	DisplayName string `json:"display_name"`
}

type registerResponse struct {
	ID          string    `json:"id"`
	Email       string    `json:"email"`
	DisplayName string    `json:"display_name"`
	CreatedAt   time.Time `json:"created_at"`
}

type errorResponse struct {
	Error string `json:"error"`
}

func register(logger *slog.Logger, service Registrar) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		mediaType, _, err := mime.ParseMediaType(r.Header.Get("Content-Type"))
		if err != nil || mediaType != "application/json" {
			respondJSON(logger, w, r, http.StatusUnsupportedMediaType,
				errorResponse{
					Error: "Content-Type must be application/json",
				})
			return
		}

		var request registerRequest

		if err := decodeJSON(w, r, &request); err != nil {
			status := http.StatusBadRequest
			message := "invalid JSON body"

			var sizeErr *http.MaxBytesError
			if errors.As(err, &sizeErr) {
				status = http.StatusRequestEntityTooLarge
				message = "request body is too large"
			}

			respondJSON(logger, w, r, status, errorResponse{
				Error: message,
			})

			return
		}

		ctx, cancel := context.WithTimeout(r.Context(), time.Second*5)
		defer cancel()

		user, err := service.Register(ctx, auth.RegisterInput{
			Email:       request.Email,
			Password:    request.Password,
			DisplayName: request.DisplayName,
		})

		if err != nil {
			switch {
			case errors.Is(err, auth.ErrInvalidInput):
				respondJSON(logger, w, r, http.StatusBadRequest,
					errorResponse{Error: "invalid registration data"})

			case errors.Is(err, auth.ErrEmailTaken):
				respondJSON(logger, w, r, http.StatusConflict,
					errorResponse{Error: "email already taken"})

			case errors.Is(err, context.Canceled):
				return

			case errors.Is(err, context.DeadlineExceeded):
				respondJSON(logger, w, r, http.StatusServiceUnavailable,
					errorResponse{Error: "registration temporarily unavailable"})

			default:
				requestID, _ := requestIDFromContext(r.Context())
				logger.Error("registration failed",
					"request_id", requestID,
					"error_type", fmt.Sprintf("%T", err),
				)

				respondJSON(logger, w, r, http.StatusInternalServerError,
					errorResponse{Error: "internal server error"})
			}

			return
		}

		respondJSON(logger, w, r, http.StatusCreated,
			registerResponse{
				ID:          user.ID,
				Email:       user.Email,
				DisplayName: user.DisplayName,
				CreatedAt:   user.CreatedAt,
			})
	}
}
