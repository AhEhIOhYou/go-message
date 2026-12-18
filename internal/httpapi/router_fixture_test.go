package httpapi_test

import (
	"io"
	"log/slog"
	"net/http"
	"testing"

	"github.com/AhEhIOhYou/go-message/internal/httpapi"
	authhttp "github.com/AhEhIOhYou/go-message/internal/httpapi/auth"
	chatshttp "github.com/AhEhIOhYou/go-message/internal/httpapi/chats"
	messageshttp "github.com/AhEhIOhYou/go-message/internal/httpapi/messages"
	usershttp "github.com/AhEhIOhYou/go-message/internal/httpapi/users"
)

type unusedRouterDependencies struct {
	httpapi.Pinger
	authhttp.Registrar
	authhttp.Authenticator
	authhttp.TokenService
	chatshttp.ChatService
	messageshttp.MessageService
	http.Handler
	usershttp.ProfileService
}

func newTestRouter(t *testing.T, deps httpapi.Dependencies) http.Handler {
	t.Helper()

	unused := unusedRouterDependencies{}
	if deps.Logger == nil {
		deps.Logger = slog.New(slog.NewTextHandler(io.Discard, nil))
	}
	if deps.Database == nil {
		deps.Database = unused
	}
	if deps.Registrar == nil {
		deps.Registrar = unused
	}
	if deps.Authenticator == nil {
		deps.Authenticator = unused
	}
	if deps.Tokens == nil {
		deps.Tokens = unused
	}
	if deps.Chats == nil {
		deps.Chats = unused
	}
	if deps.Messages == nil {
		deps.Messages = unused
	}
	if deps.WebSocket == nil {
		deps.WebSocket = unused
	}
	if deps.Users == nil {
		deps.Users = unused
	}

	router, err := httpapi.NewRouter(deps)
	requireNoError(t, err)
	return router
}
