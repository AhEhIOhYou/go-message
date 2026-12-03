package httpx

import (
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"
)

func DecodeJSON(w http.ResponseWriter, r *http.Request, target any) error {
	r.Body = http.MaxBytesReader(w, r.Body, 16*1024)

	decoder := json.NewDecoder(r.Body)
	decoder.DisallowUnknownFields()

	if err := decoder.Decode(target); err != nil {
		return err
	}

	var extra any
	err := decoder.Decode(&extra)

	if errors.Is(err, io.EOF) {
		return nil
	}

	if err != nil {
		return err
	}

	return errors.New("request body must contain one JSON value")
}

func RespondJSON(
	logger *slog.Logger,
	w http.ResponseWriter,
	r *http.Request,
	status int,
	body any,
) {
	data, err := json.Marshal(body)
	if err != nil {
		requestID, _ := RequestID(r.Context())
		logger.Error("encode response failed", "request_id", requestID, "error", err)

		status = http.StatusInternalServerError
		data = []byte(`{"error":"internal server error"}`)
	}

	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)

	if _, err := w.Write(data); err != nil {
		requestID, _ := RequestID(r.Context())
		logger.Warn("write response failed", "request_id", requestID, "error", err)
	}
}

type ErrorResponse struct {
	Error string `json:"error"`
}

func Unauthorized(logger *slog.Logger, w http.ResponseWriter, r *http.Request) {
	w.Header().Set("WWW-Authenticate", "Bearer")
	RespondJSON(logger, w, r, http.StatusUnauthorized,
		ErrorResponse{Error: "authentication required"})
}
