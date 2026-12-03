package httpapi

import (
	"encoding/json"
	"log/slog"
	"net/http"

	"context"
	"time"
)

type Pinger interface {
	Ping(context.Context) error
}

func NewRouter(
	logger *slog.Logger,
	database Pinger,
	registrar Registrar,
	authenticator Authenticator,
	tokens TokenService,
) http.Handler {
	mux := http.NewServeMux()

	mux.HandleFunc("GET /healthz", healthz)
	mux.HandleFunc("GET /readyz", readyz(database))

	mux.HandleFunc("POST /auth/register", register(logger, registrar))
	mux.HandleFunc("POST /auth/login", login(logger, authenticator, tokens))

	mux.Handle("GET /me", requireAuth(logger, tokens, me(logger)))

	return withRequestID(withAccessLog(logger, mux))
}

func healthz(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusOK)

	_ = json.NewEncoder(w).Encode(map[string]string{
		"status": "ok",
	})
}

func readyz(database Pinger) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		ctx, cancel := context.WithTimeout(r.Context(), time.Second)
		defer cancel()

		status := http.StatusOK
		body := map[string]string{"status": "ready"}

		if err := database.Ping(ctx); err != nil {
			status = http.StatusServiceUnavailable
			body["status"] = "unavailable"
		}

		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(status)

		_ = json.NewEncoder(w).Encode(body)
	}
}
