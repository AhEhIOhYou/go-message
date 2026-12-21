package httpapi

import (
	"errors"
	"log/slog"
	"net/http"

	"github.com/AhEhIOhYou/go-message/internal/attachments"
	authhttp "github.com/AhEhIOhYou/go-message/internal/httpapi/auth"
	chatshttp "github.com/AhEhIOhYou/go-message/internal/httpapi/chats"
	messageshttp "github.com/AhEhIOhYou/go-message/internal/httpapi/messages"
	notificationshttp "github.com/AhEhIOhYou/go-message/internal/httpapi/notifications"
	usershttp "github.com/AhEhIOhYou/go-message/internal/httpapi/users"
	"github.com/AhEhIOhYou/go-message/internal/notifications"
)

type Dependencies struct {
	Logger        *slog.Logger
	Database      Pinger
	Registrar     authhttp.Registrar
	Authenticator authhttp.Authenticator
	Tokens        authhttp.TokenService
	Sessions      *authhttp.Sessions
	Chats         chatshttp.ChatService
	Messages      messageshttp.MessageService
	WebSocket     http.Handler
	Users         usershttp.ProfileService
	Attachments   *attachments.Service
	Notifications *notifications.Service
}

func NewRouter(deps Dependencies) (http.Handler, error) {
	if deps.Logger == nil ||
		deps.Database == nil ||
		deps.Registrar == nil ||
		deps.Authenticator == nil ||
		deps.Tokens == nil ||
		deps.Chats == nil ||
		deps.Messages == nil ||
		deps.WebSocket == nil ||
		deps.Users == nil {
		return nil, errors.New("httpapi: router dependencies are incomplete")
	}

	mux := http.NewServeMux()
	mux.Handle("GET /{$}", http.RedirectHandler("/assets/", http.StatusTemporaryRedirect))

	jsonBody := func(handler http.Handler) http.Handler {
		return requireJSON(deps.Logger, handler)
	}
	protected := func(handler http.Handler) http.Handler {
		return requireAuth(deps.Logger, deps.Tokens, handler)
	}
	protectedJSON := func(handler http.Handler) http.Handler {
		return protected(jsonBody(handler))
	}

	mux.HandleFunc("GET /healthz", healthz)
	mux.HandleFunc("GET /readyz", readyz(deps.Database))

	mux.Handle("POST /auth/register", jsonBody(authhttp.Register(deps.Logger, deps.Registrar)))
	mux.Handle("POST /auth/login", jsonBody(authhttp.Login(deps.Logger, deps.Authenticator, deps.Tokens, deps.Sessions)))
	if deps.Sessions != nil {
		mux.Handle("POST /auth/refresh", jsonBody(deps.Sessions.Refresh(deps.Logger, deps.Tokens)))
		mux.Handle("POST /auth/logout", jsonBody(deps.Sessions.Logout(deps.Logger)))
	}

	mux.Handle("GET /me", protected(usershttp.Me(deps.Logger, deps.Users)))
	mux.Handle("PUT /me/username", protectedJSON(usershttp.SetUsername(deps.Logger, deps.Users)))
	mux.Handle("GET /users", protected(usershttp.Search(deps.Logger, deps.Users)))

	mux.Handle("POST /chats/groups", protectedJSON(chatshttp.CreateGroup(deps.Logger, deps.Chats)))
	mux.Handle("POST /chats/direct", protectedJSON(chatshttp.OpenDirect(deps.Logger, deps.Chats)))
	mux.Handle("GET /chats", protected(chatshttp.ListChats(deps.Logger, deps.Chats)))
	mux.Handle("PUT /chats/{chatID}/mute",
		protectedJSON(chatshttp.SetMuted(deps.Logger, deps.Chats)),
	)
	mux.Handle(
		"POST /chats/{chatID}/members",
		protectedJSON(chatshttp.AddMember(deps.Logger, deps.Chats)),
	)
	mux.Handle(
		"DELETE /chats/{chatID}/members/{userID}",
		protected(chatshttp.RemoveMember(deps.Logger, deps.Chats)),
	)
	mux.Handle(
		"POST /chats/{chatID}/messages",
		protectedJSON(messageshttp.SendMessage(deps.Logger, deps.Messages)))
	mux.Handle(
		"GET /chats/{chatID}/messages",
		protected(messageshttp.History(deps.Logger, deps.Messages)),
	)
	mux.Handle(
		"GET /chats/{chatID}/members",
		protected(chatshttp.ListMembers(deps.Logger, deps.Chats)),
	)
	mux.Handle(
		"PATCH /chats/{chatID}",
		protectedJSON(chatshttp.RenameGroup(deps.Logger, deps.Chats)),
	)
	mux.Handle(
		"PUT /chats/{chatID}/members/{userID}/admin",
		protected(chatshttp.GrantAdmin(deps.Logger, deps.Chats)),
	)
	mux.Handle(
		"PUT /chats/{chatID}/read",
		protectedJSON(messageshttp.MarkRead(deps.Logger, deps.Messages)),
	)
	mux.Handle("PATCH /chats/{chatID}/messages/{messageID}",
		protectedJSON(messageshttp.ChangeMessage(deps.Logger, deps.Messages)))
	mux.Handle("DELETE /chats/{chatID}/messages/{messageID}",
		protected(messageshttp.ChangeMessage(deps.Logger, deps.Messages)))

	mux.Handle("PUT /chats/{chatID}/messages/{messageID}/reactions/{reaction}",
		protected(messageshttp.SetReaction(deps.Logger, deps.Messages)))
	mux.Handle("DELETE /chats/{chatID}/messages/{messageID}/reactions/{reaction}",
		protected(messageshttp.SetReaction(deps.Logger, deps.Messages)))

	if deps.Attachments != nil {
		mux.Handle("POST /chats/{chatID}/attachments",
			protected(messageshttp.UploadAttachment(deps.Logger, deps.Attachments)))
		mux.Handle("GET /chats/{chatID}/attachments/{attachmentID}",
			protected(messageshttp.DownloadAttachment(deps.Logger, deps.Attachments)))
	}

	if deps.Notifications != nil {
		mux.Handle("GET /auth/push/key",
			protected(notificationshttp.PublicKey(
				deps.Logger, deps.Notifications,
			)),
		)

		handler := notificationshttp.Subscription(
			deps.Logger, deps.Notifications,
		)

		mux.Handle("PUT /auth/push/subscription",
			protectedJSON(handler),
		)

		mux.Handle("DELETE /auth/push/subscription",
			protectedJSON(handler),
		)
	}

	mux.Handle("GET /chats/{chatID}/ws", deps.WebSocket)

	assets := http.StripPrefix("/assets/", http.FileServer(http.Dir("web")))
	mux.HandleFunc("GET /assets/", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "no-cache")
		assets.ServeHTTP(w, r)
	})

	return withRequestID(deps.Logger, withAccessLog(deps.Logger, mux)), nil
}
