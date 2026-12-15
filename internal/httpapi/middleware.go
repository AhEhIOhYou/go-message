package httpapi

import (
	"bufio"
	"crypto/rand"
	"encoding/hex"
	"log/slog"
	"net"
	"net/http"
	"time"

	"github.com/AhEhIOhYou/go-message/internal/httpapi/httpx"
)

const requestIDHEader = "X-Request-ID"

func withRequestID(logger *slog.Logger, next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		requestID, err := newRequestID()
		if err != nil {
			httpx.RespondError(logger, w, r, "http.request_id", err)
			return
		}

		ctx := httpx.WithRequestID(r.Context(), requestID)

		w.Header().Set(requestIDHEader, requestID)

		next.ServeHTTP(w, r.WithContext(ctx))
	})
}

func newRequestID() (string, error) {
	bytes := make([]byte, 16)

	if _, err := rand.Read(bytes); err != nil {
		return "", err
	}

	return hex.EncodeToString(bytes), nil
}

type statusWriter struct {
	http.ResponseWriter
	status int
}

func withAccessLog(logger *slog.Logger, next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		startedAt := time.Now()

		response := &statusWriter{
			ResponseWriter: w,
		}

		next.ServeHTTP(response, r)

		requestID, _ := httpx.RequestID(r.Context())

		logger.Info(
			"request completed",
			"request_id", requestID,
			"method", r.Method,
			"path", r.URL.Path,
			"status", response.statusCode(),
			"duration", time.Since(startedAt),
		)

	})
}

func (w *statusWriter) WriteHeader(status int) {
	w.status = status
	w.ResponseWriter.WriteHeader(status)
}

func (w *statusWriter) Write(body []byte) (int, error) {
	if w.status == 0 {
		w.WriteHeader(http.StatusOK)
	}

	return w.ResponseWriter.Write(body)
}

func (w *statusWriter) statusCode() int {
	if w.status == 0 {
		return http.StatusOK
	}

	return w.status
}

func (w *statusWriter) Unwrap() http.ResponseWriter {
	return w.ResponseWriter
}

func (w *statusWriter) Hijack() (net.Conn, *bufio.ReadWriter, error) {
	return http.NewResponseController(w.ResponseWriter).Hijack()
}
