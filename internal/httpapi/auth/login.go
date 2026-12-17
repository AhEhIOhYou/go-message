package authhttp

import (
	"context"
	"log/slog"
	"net/http"
	"time"

	"github.com/AhEhIOhYou/go-message/internal/auth"
	"github.com/AhEhIOhYou/go-message/internal/httpapi/httpx"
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

func Login(
	logger *slog.Logger,
	service Authenticator,
	tokens TokenService,
	sessions *Sessions,
) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "no-store")

		var request loginRequest
		if err := httpx.DecodeJSON(w, r, &request); err != nil {
			httpx.RespondDecodeError(logger, w, r, err)
			return
		}

		ctx, cancel := context.WithTimeout(r.Context(), 5*time.Second)
		defer cancel()

		user, err := service.Authenticate(ctx, auth.LoginInput{
			Email:    request.Email,
			Password: request.Password,
		})

		if err != nil {
			httpx.RespondError(logger, w, r, "auth.login", err)
			return
		}

		accessToken, err := tokens.Issue(user.ID)
		if err != nil {
			httpx.RespondError(logger, w, r, "auth.issue_token", err)
			return
		}
		if sessions != nil {
			refresh, err := sessions.service.Start(ctx, user.ID)
			if err != nil {
				httpx.RespondError(logger, w, r, "auth.start_session", err)
				return
			}
			sessions.setCookie(w, r, refresh)
		}

		httpx.RespondJSON(logger, w, r, http.StatusOK, loginResponse{
			AccessToken: accessToken,
			TokenType:   "Bearer",
		})
	}
}
