package authhttp

import (
	"context"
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
			httpx.RespondDecodeError(logger, w, r, err)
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
			httpx.RespondError(logger, w, r, "auth.register", err)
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
