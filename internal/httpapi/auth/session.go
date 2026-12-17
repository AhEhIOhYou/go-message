package authhttp

import (
	"context"
	"log/slog"
	"net/http"
	"time"

	"github.com/AhEhIOhYou/go-message/internal/auth"
	"github.com/AhEhIOhYou/go-message/internal/httpapi/httpx"
)

const refreshCookie = "messenger_refresh"

type Sessions struct {
	service *auth.Sessions
	secure  bool
}

func NewSessions(service *auth.Sessions, secure bool) *Sessions {
	return &Sessions{service: service, secure: secure}
}

func (s *Sessions) Refresh(logger *slog.Logger, tokens TokenService) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "no-store")
		ctx, cancel := context.WithTimeout(r.Context(), 5*time.Second)
		defer cancel()

		session, err := s.service.Refresh(ctx, readRefreshCookie(r))
		if err != nil {
			httpx.RespondError(logger, w, r, "auth.refresh", err)
			return
		}
		token, err := tokens.Issue(session.UserID)
		if err != nil {
			httpx.RespondError(logger, w, r, "auth.issue_token", err)
			return
		}

		s.setCookie(w, r, session)
		httpx.RespondJSON(logger, w, r, http.StatusOK, struct {
			AccessToken string `json:"access_token"`
			UserID      string `json:"user_id"`
		}{AccessToken: token, UserID: session.UserID})
	}
}

func (s *Sessions) Logout(logger *slog.Logger) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "no-store")
		ctx, cancel := context.WithTimeout(r.Context(), 5*time.Second)
		defer cancel()

		if err := s.service.End(ctx, readRefreshCookie(r)); err != nil {
			httpx.RespondError(logger, w, r, "auth.logout", err)
			return
		}
		s.setCookie(w, r, auth.Refresh{})
		w.WriteHeader(http.StatusNoContent)
	}
}

func readRefreshCookie(r *http.Request) string {
	cookie, err := r.Cookie(refreshCookie)
	if err != nil {
		return ""
	}
	return cookie.Value
}

func (s *Sessions) setCookie(w http.ResponseWriter, r *http.Request, refresh auth.Refresh) {
	maxAge := -1
	if refresh.Token != "" {
		maxAge = max(1, int(time.Until(refresh.ExpiresAt).Seconds()))
	}
	http.SetCookie(w, &http.Cookie{
		Name: refreshCookie, Value: refresh.Token, Path: "/auth/",
		Expires: refresh.ExpiresAt, MaxAge: maxAge,
		HttpOnly: true, Secure: s.secure || r.TLS != nil, SameSite: http.SameSiteStrictMode,
	})
}
