package usershttp

import (
	"context"
	"log/slog"
	"net/http"
	"time"

	"github.com/AhEhIOhYou/go-message/internal/httpapi/httpx"
	"github.com/AhEhIOhYou/go-message/internal/users"
)

type ProfileService interface {
	Profile(ctx context.Context, userID string) (users.PublicProfile, error)
	SetUsername(ctx context.Context, userID, username string) error
	SearchByUsername(ctx context.Context, prefix string) ([]users.PublicProfile, error)
}

type profileResponse struct {
	ID          string  `json:"id"`
	Username    *string `json:"username"`
	DisplayName string  `json:"display_name"`
}

func toProfileResponse(profile users.PublicProfile) profileResponse {
	return profileResponse{
		ID:          profile.ID,
		Username:    profile.Username,
		DisplayName: profile.DisplayName,
	}
}

func Me(logger *slog.Logger, service ProfileService) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		userID, ok := httpx.UserID(r.Context())
		if !ok || userID == "" {
			httpx.Unauthorized(logger, w, r)
			return
		}

		ctx, cancel := context.WithTimeout(r.Context(), 5*time.Second)
		defer cancel()

		profile, err := service.Profile(ctx, userID)
		if err != nil {
			httpx.RespondError(logger, w, r, "users.me", err)
			return
		}

		w.Header().Set("Cache-Control", "no-store")
		httpx.RespondJSON(logger, w, r, http.StatusOK, toProfileResponse(profile))
	}
}

func SetUsername(logger *slog.Logger, service ProfileService) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		userID, ok := httpx.UserID(r.Context())
		if !ok || userID == "" {
			httpx.Unauthorized(logger, w, r)
			return
		}

		var input struct {
			Username string `json:"username"`
		}

		if err := httpx.DecodeJSON(w, r, &input); err != nil {
			httpx.RespondDecodeError(logger, w, r, err)
			return
		}

		ctx, cancel := context.WithTimeout(r.Context(), 5*time.Second)
		defer cancel()

		if err := service.SetUsername(ctx, userID, input.Username); err != nil {
			httpx.RespondError(logger, w, r, "users.set_username", err)
			return
		}

		w.WriteHeader(http.StatusNoContent)
	}
}

func Search(logger *slog.Logger, service ProfileService) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		ctx, cancel := context.WithTimeout(r.Context(), 5*time.Second)
		defer cancel()

		profiles, err := service.SearchByUsername(ctx, r.URL.Query().Get("q"))
		if err != nil {
			httpx.RespondError(logger, w, r, "users.search", err)
			return
		}

		items := make([]profileResponse, 0, len(profiles))
		for _, profile := range profiles {
			items = append(items, toProfileResponse(profile))
		}

		w.Header().Set("Cache-Control", "no-store")
		httpx.RespondJSON(logger, w, r, http.StatusOK, map[string]any{"items": items})
	}
}
