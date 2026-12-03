package authhttp

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"time"

	"github.com/AhEhIOhYou/go-message/internal/auth"
	"github.com/AhEhIOhYou/go-message/internal/httpapi/httpx"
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

func Register(logger *slog.Logger, service Registrar) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		var request registerRequest

		if err := httpx.DecodeJSON(w, r, &request); err != nil {
			status := http.StatusBadRequest
			message := "invalid JSON body"

			var sizeErr *http.MaxBytesError
			if errors.As(err, &sizeErr) {
				status = http.StatusRequestEntityTooLarge
				message = "request body is too large"
			}

			httpx.RespondJSON(logger, w, r, status, httpx.ErrorResponse{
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
				httpx.RespondJSON(logger, w, r, http.StatusBadRequest,
					httpx.ErrorResponse{Error: "invalid registration data"})

			case errors.Is(err, auth.ErrEmailTaken):
				httpx.RespondJSON(logger, w, r, http.StatusConflict,
					httpx.ErrorResponse{Error: "email already taken"})

			case errors.Is(err, context.Canceled):
				return

			case errors.Is(err, context.DeadlineExceeded):
				httpx.RespondJSON(logger, w, r, http.StatusServiceUnavailable,
					httpx.ErrorResponse{Error: "registration temporarily unavailable"})

			default:
				requestID, _ := httpx.RequestID(r.Context())
				logger.Error("registration failed",
					"request_id", requestID,
					"error_type", fmt.Sprintf("%T", err),
				)

				httpx.RespondJSON(logger, w, r, http.StatusInternalServerError,
					httpx.ErrorResponse{Error: "internal server error"})
			}

			return
		}

		httpx.RespondJSON(logger, w, r, http.StatusCreated,
			registerResponse{
				ID:          user.ID,
				Email:       user.Email,
				DisplayName: user.DisplayName,
				CreatedAt:   user.CreatedAt,
			})
	}
}
