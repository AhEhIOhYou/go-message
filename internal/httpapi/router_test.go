package httpapi_test

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/AhEhIOhYou/go-message/internal/auth"
	"github.com/AhEhIOhYou/go-message/internal/chats"
	"github.com/AhEhIOhYou/go-message/internal/httpapi"
	"github.com/AhEhIOhYou/go-message/internal/messages"
	"github.com/AhEhIOhYou/go-message/internal/users"
)

type healthyDatabase struct{}

func (healthyDatabase) Ping(context.Context) error {
	return nil
}

type databaseStub struct {
	err error
}

func (db databaseStub) Ping(context.Context) error {
	return db.err
}

type waitingDatabase struct {
	err error
}

func (db *waitingDatabase) Ping(ctx context.Context) error {
	<-ctx.Done()

	db.err = ctx.Err()

	return db.err
}

type unusedRegistrar struct{}

func (unusedRegistrar) Register(
	context.Context,
	auth.RegisterInput,
) (auth.User, error) {
	panic("registration must not be called in health/readiness tests")
}

func TestHealthz(t *testing.T) {
	request := httptest.NewRequest(http.MethodGet, "/healthz", nil)
	response := httptest.NewRecorder()

	router := newTestRouter(t, httpapi.Dependencies{})
	router.ServeHTTP(response, request)

	result := response.Result()
	defer result.Body.Close()

	if result.StatusCode != http.StatusOK {
		t.Fatalf("status = %d, want %d", result.StatusCode, http.StatusOK)
	}

	if got := result.Header.Get("Content-Type"); got != "application/json" {
		t.Fatalf("Content-Type = %q, want %q", got, "application/json")
	}

	var body struct {
		Status string `json:"status"`
	}

	if err := json.NewDecoder(result.Body).Decode(&body); err != nil {
		t.Fatalf("decode response body: %v", err)
	}

	if body.Status != "ok" {
		t.Fatalf("status body field = %q, want %q", body.Status, "ok")
	}
}

func TestReadyz(t *testing.T) {
	tests := []struct {
		name        string
		databaseErr error
		wantStatus  int
		wantBody    string
	}{
		{
			name:       "database available",
			wantStatus: http.StatusOK,
			wantBody:   "ready",
		},
		{
			name:        "database unavailable",
			databaseErr: errors.New("connection refused"),
			wantStatus:  http.StatusServiceUnavailable,
			wantBody:    "unavailable",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			logger := slog.New(slog.NewTextHandler(io.Discard, nil))
			database := databaseStub{err: tt.databaseErr}
			router := newTestRouter(t, httpapi.Dependencies{
				Logger:   logger,
				Database: database,
			})

			request := httptest.NewRequest(http.MethodGet, "/readyz", nil)
			response := httptest.NewRecorder()

			router.ServeHTTP(response, request)

			result := response.Result()
			defer result.Body.Close()

			if result.StatusCode != tt.wantStatus {
				t.Fatalf(
					"status = %d, want %d",
					result.StatusCode,
					tt.wantStatus,
				)
			}

			var body struct {
				Status string `json:"status"`
			}

			if err := json.NewDecoder(result.Body).Decode(&body); err != nil {
				t.Fatalf("decode response: %v", err)
			}

			if body.Status != tt.wantBody {
				t.Fatalf(
					"body status = %q, want %q",
					body.Status,
					tt.wantBody,
				)
			}
		})
	}
}

func TestReadyzDatabaseTimeout(t *testing.T) {
	database := &waitingDatabase{}
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	router := newTestRouter(t, httpapi.Dependencies{
		Logger:   logger,
		Database: database,
	})

	request := httptest.NewRequest(http.MethodGet, "/readyz", nil)
	response := httptest.NewRecorder()

	router.ServeHTTP(response, request)

	if !errors.Is(database.err, context.DeadlineExceeded) {
		t.Fatalf(
			"database error = %v, want deadline exceeded",
			database.err,
		)
	}

	if response.Code != http.StatusServiceUnavailable {
		t.Fatalf(
			"status = %d, want %d",
			response.Code,
			http.StatusServiceUnavailable,
		)
	}
}

func TestReadyzRequestCanceled(t *testing.T) {
	database := &waitingDatabase{}
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	router := newTestRouter(t, httpapi.Dependencies{
		Logger:   logger,
		Database: database,
	})

	requestCtx, cancel := context.WithCancel(context.Background())
	defer cancel()

	request := httptest.NewRequest(http.MethodGet, "/readyz", nil)
	request = request.WithContext(requestCtx)

	response := httptest.NewRecorder()

	cancel()

	router.ServeHTTP(response, request)

	if !errors.Is(database.err, context.Canceled) {
		t.Fatalf(
			"database error = %v, want context canceled",
			database.err,
		)
	}

	if response.Code != http.StatusServiceUnavailable {
		t.Fatalf(
			"status = %d, want %d",
			response.Code,
			http.StatusServiceUnavailable,
		)
	}
}

type unusedAuthenticator struct{}

func (unusedAuthenticator) Authenticate(
	context.Context,
	auth.LoginInput,
) (auth.User, error) {
	panic("unexpected authentication call")
}

type unusedTokens struct{}

func (unusedTokens) Issue(string) (string, error) {
	panic("unexpected token issue")
}

func (unusedTokens) Parse(string) (string, error) {
	panic("unexpected token parsing")
}

type unusedChatService struct{}

func (unusedChatService) CreateGroup(
	context.Context,
	string,
	string,
) (chats.Chat, error) {
	panic("unexpected chat creation")
}
func (unusedChatService) ListForUser(
	context.Context,
	string,
) ([]chats.ChatSummary, error) {
	panic("unexpected chat list")
}

func (unusedChatService) OpenDirect(
	context.Context,
	string,
	string,
) (chats.Chat, error) {
	panic("unexpected direct chat creation")
}

type unusedMessageService struct{}

func (unusedMessageService) Send(
	context.Context,
	string,
	string,
	messages.SendInput,
) (messages.SendResult, error) {
	panic("unexpected message sending")
}

func (unusedMessageService) History(
	context.Context,
	string,
	messages.HistoryQuery,
) (messages.HistoryPage, error) {
	panic("unexpected message history")
}

func (unusedMessageService) MarkRead(
	context.Context, string, string, string,
) (int64, error) {
	panic("unexpected MarkRead")
}

func (unusedChatService) AddMember(
	context.Context,
	string,
	string,
	string,
) error {
	panic("unexpected member addition")
}

func (unusedChatService) RemoveMember(
	context.Context,
	string,
	string,
	string,
) error {
	panic("unexpected member removal")
}

func newTestRouter(t *testing.T, deps httpapi.Dependencies) http.Handler {
	t.Helper()

	if deps.Logger == nil {
		deps.Logger = slog.New(slog.NewTextHandler(io.Discard, nil))
	}
	if deps.Database == nil {
		deps.Database = healthyDatabase{}
	}
	if deps.Registrar == nil {
		deps.Registrar = unusedRegistrar{}
	}
	if deps.Authenticator == nil {
		deps.Authenticator = unusedAuthenticator{}
	}
	if deps.Tokens == nil {
		deps.Tokens = unusedTokens{}
	}
	if deps.Chats == nil {
		deps.Chats = unusedChatService{}
	}
	if deps.Messages == nil {
		deps.Messages = unusedMessageService{}
	}
	if deps.WebSocket == nil {
		deps.WebSocket = http.HandlerFunc(func(
			http.ResponseWriter,
			*http.Request,
		) {
			panic("unexpected websocket connection")
		})
	}

	if deps.Users == nil {
		deps.Users = unusedProfileService{}
	}

	router, err := httpapi.NewRouter(deps)
	if err != nil {
		t.Fatalf("create test router: %v", err)
	}

	return router
}

type unusedProfileService struct{}

func (unusedProfileService) Profile(context.Context, string) (users.PublicProfile, error) {
	panic("unexpected profile lookup")
}

func (unusedProfileService) SetUsername(context.Context, string, string) error {
	panic("unexpected username update")
}

func (unusedProfileService) SearchByUsername(context.Context, string) ([]users.PublicProfile, error) {
	panic("unexpected user search")
}

type meProfileService struct {
	unusedProfileService
}

func (meProfileService) Profile(
	_ context.Context,
	userID string,
) (users.PublicProfile, error) {
	return users.PublicProfile{
		ID:          userID,
		DisplayName: "Test User",
	}, nil
}

func (unusedChatService) ListMembers(context.Context, string, string) ([]chats.ChatParticipant, error) {
	panic("unexpected member list")
}

func (unusedChatService) RenameGroup(context.Context, string, string, string) error {
	panic("unexpected group rename")
}

func (unusedChatService) GrantAdmin(context.Context, string, string, string) error {
	panic("unexpected admin grant")
}

func (unusedMessageService) Edit(context.Context, string, string, string, string) (messages.Message, error) {
	panic("unexpected Edit")
}

func (unusedMessageService) Delete(context.Context, string, string, string) error {
	panic("unexpected Delete")
}

func (unusedMessageService) SetReaction(context.Context, string, string, string, string, bool) (messages.Message, error) {
	panic("unexpected SetReaction")
}

func (unusedChatService) SetMuted(context.Context, string, string, bool) error {
	panic("unexpected SetMuted")
}
