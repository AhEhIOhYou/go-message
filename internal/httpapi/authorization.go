package httpapi

import (
	"context"
	"log/slog"
	"net/http"
	"strings"
)

type userIDContextKey struct{}

func requireAuth(
	logger *slog.Logger,
	tokens TokenService,
	next http.Handler,
) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		parts := strings.Fields(r.Header.Get("Authorization"))

		if len(parts) != 2 || !strings.EqualFold(parts[0], "Bearer") {
			writeUnauthorized(logger, w, r)
			return
		}

		userID, err := tokens.Parse(parts[1])
		if err != nil {
			writeUnauthorized(logger, w, r)
			return
		}

		ctx := context.WithValue(r.Context(), userIDContextKey{}, userID)
		next.ServeHTTP(w, r.WithContext(ctx))
	})
}

func writeUnauthorized(
	logger *slog.Logger,
	w http.ResponseWriter,
	r *http.Request,
) {
	w.Header().Set("WWW-Authenticate", "Bearer")

	respondJSON(logger, w, r, http.StatusUnauthorized,
		errorResponse{Error: "authentication required"})
}

func me(logger *slog.Logger) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		userID, ok := r.Context().Value(userIDContextKey{}).(string)
		if !ok || userID == "" {
			writeUnauthorized(logger, w, r)
			return
		}

		w.Header().Set("Cache-Control", "no-store")

		respondJSON(logger, w, r, http.StatusOK,
			map[string]string{"id": userID})
	}
}
