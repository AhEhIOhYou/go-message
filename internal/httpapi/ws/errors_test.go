package wshttp

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/AhEhIOhYou/go-message/internal/auth"
	"github.com/AhEhIOhYou/go-message/internal/httpapi/httpx"
	messageshttp "github.com/AhEhIOhYou/go-message/internal/httpapi/messages"
	"github.com/AhEhIOhYou/go-message/internal/messages"
	"github.com/AhEhIOhYou/go-message/internal/realtime"
	"github.com/coder/websocket"
	"github.com/coder/websocket/wsjson"
)

type errorRepository struct{ err error }

func (r errorRepository) Create(context.Context, string, string, messages.SendInput) (messages.SendResult, error) {
	return messages.SendResult{}, r.err
}

func (errorRepository) History(context.Context, string, messages.HistoryQuery) ([]messages.Message, error) {
	return []messages.Message{}, nil
}

func (errorRepository) MarkRead(
	context.Context, string, string, string,
) (int64, error) {
	panic("unexpected MarkRead")
}

// Exercise the real service and both transports without mutating a database.
func TestHTTPAndWebSocketErrorsMatch(t *testing.T) {
	const chatID = "11111111-1111-4111-8111-111111111111"
	const userID = "22222222-2222-4222-8222-222222222222"
	const messageID = "33333333-3333-4333-8333-333333333333"
	tests := []struct {
		name          string
		body          string
		clientID      string
		repositoryErr error
		status        int
		code          string
		field         string
	}{
		{"blank body", "  ", messageID, nil, 400, "validation_error", "body"},
		{"invalid client ID", "hello", "bad-id", nil, 400, "validation_error", "client_message_id"},
		{"idempotency conflict", "hello", messageID, messages.ErrIdempotencyConflict, 409, "idempotency_conflict", "client_message_id"},
		{"membership revoked", "hello", messageID, messages.ErrChatUnavailable, 404, "chat_not_found", ""},
		{"timeout", "hello", messageID, context.DeadlineExceeded, 503, "temporarily_unavailable", ""},
		{"unexpected failure", "hello", messageID, errors.New("private storage diagnostic"), 500, "internal_error", ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
			defer cancel()
			logger := slog.New(slog.NewJSONHandler(io.Discard, nil))
			hub := realtime.NewHub()
			defer hub.Close()
			service := messages.NewService(errorRepository{err: tt.repositoryErr}, hub)
			tokens, err := auth.NewJWT(strings.Repeat("s", 32), time.Minute)
			if err != nil {
				t.Fatal(err)
			}
			token, err := tokens.Issue(userID)
			if err != nil {
				t.Fatal(err)
			}
			handler := NewHandler(ctx, logger, tokens, service, hub)

			mux := http.NewServeMux()
			mux.Handle("GET /chats/{chatID}/ws", handler)

			mux.HandleFunc("POST /chats/{chatID}/messages", func(
				w http.ResponseWriter,
				r *http.Request,
			) {
				r = r.WithContext(httpx.WithUserID(r.Context(), userID))
				messageshttp.SendMessage(logger, service).ServeHTTP(w, r)
			})

			server := httptest.NewServer(mux)
			defer server.Close()

			conn, _, err := websocket.Dial(ctx, "ws"+strings.TrimPrefix(server.URL, "http")+"/chats/"+chatID+"/ws", nil)
			if err != nil {
				t.Fatal(err)
			}
			defer conn.CloseNow()
			if err := wsjson.Write(ctx, conn, clientFrame{Type: "auth", Token: token}); err != nil {
				t.Fatal(err)
			}
			var ready serverFrame
			if err := wsjson.Read(ctx, conn, &ready); err != nil {
				t.Fatal(err)
			}
			if ready.Type != "ready" || ready.Code != "" || ready.Error != "" {
				t.Fatalf("ready = %#v", ready)
			}

			payload, err := json.Marshal(map[string]string{"body": tt.body, "client_message_id": tt.clientID})
			if err != nil {
				t.Fatal(err)
			}
			request, err := http.NewRequestWithContext(ctx, http.MethodPost, server.URL+"/chats/"+chatID+"/messages", strings.NewReader(string(payload)))
			if err != nil {
				t.Fatal(err)
			}
			request.Header.Set("Content-Type", "application/json")
			response, err := server.Client().Do(request)
			if err != nil {
				t.Fatal(err)
			}
			defer response.Body.Close()
			var httpError httpx.ErrorResponse
			if err := json.NewDecoder(response.Body).Decode(&httpError); err != nil {
				t.Fatal(err)
			}
			if response.StatusCode != tt.status || httpError.Code != tt.code || httpError.Field != tt.field {
				t.Fatalf("HTTP = %d %#v", response.StatusCode, httpError)
			}
			if err := wsjson.Write(ctx, conn, clientFrame{
				Type: "message.send", RequestID: "attempt-1", ClientMessageID: tt.clientID, Body: tt.body,
			}); err != nil {
				t.Fatal(err)
			}
			var reply serverFrame
			if err := wsjson.Read(ctx, conn, &reply); err != nil {
				t.Fatal(err)
			}
			if reply.Type != "error" || reply.RequestID != "attempt-1" || reply.Code != httpError.Code ||
				reply.Error != httpError.Error || reply.Field != httpError.Field || reply.Message != nil {
				t.Fatalf("WS = %#v, HTTP = %#v", reply, httpError)
			}
			if strings.Contains(reply.Error, "private") {
				t.Fatal("internal diagnostic exposed")
			}

			// An invalid command gets details and leaves the socket usable.
			if err := wsjson.Write(ctx, conn, clientFrame{Type: "unknown", RequestID: "attempt-2"}); err != nil {
				t.Fatal(err)
			}
			if err := wsjson.Read(ctx, conn, &reply); err != nil {
				t.Fatal(err)
			}
			if reply.Code != "invalid_command" || reply.Field != "type" || reply.RequestID != "attempt-2" {
				t.Fatalf("invalid command = %#v", reply)
			}

			shutdownResult := make(chan error, 1)

			go func() {
				shutdownResult <- handler.Shutdown(ctx)
			}()

			if _, _, err := conn.Read(ctx); err == nil {
				t.Fatal("WebSocket stayed open after shutdown")
			}

			if err := <-shutdownResult; err != nil {
				t.Fatalf("shutdown WebSocket: %v", err)
			}

			stoppedRequest := httptest.NewRequest(
				http.MethodGet,
				"/chats/"+chatID+"/ws",
				nil,
			)
			stoppedResponse := httptest.NewRecorder()

			handler.ServeHTTP(stoppedResponse, stoppedRequest)

			if stoppedResponse.Code != http.StatusServiceUnavailable {
				t.Fatalf(
					"new connection status = %d, want 503",
					stoppedResponse.Code,
				)
			}
		})
	}
}

func (errorRepository) Edit(context.Context, string, string, string, string) (messages.Message, error) {
	panic("unexpected Edit")
}

func (errorRepository) Delete(context.Context, string, string, string) (messages.Message, error) {
	panic("unexpected Delete")
}

func (errorRepository) SetReaction(context.Context, string, string, string, string, bool) (messages.ReactionResult, error) {
	panic("unexpected SetReaction")
}
