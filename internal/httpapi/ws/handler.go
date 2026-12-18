package wshttp

import (
	"context"
	"log/slog"
	"net/http"
	"strings"
	"sync"
	"time"

	"github.com/AhEhIOhYou/go-message/internal/apperr"
	"github.com/AhEhIOhYou/go-message/internal/auth"
	"github.com/AhEhIOhYou/go-message/internal/httpapi/httpx"
	"github.com/AhEhIOhYou/go-message/internal/messages"
	"github.com/AhEhIOhYou/go-message/internal/realtime"
	"github.com/coder/websocket"
	"github.com/coder/websocket/wsjson"
)

const statusAccessTokenInvalid websocket.StatusCode = 4001

type Handler struct {
	appCtx context.Context
	stop   context.CancelFunc

	logger   *slog.Logger
	tokens   *auth.JWT
	messages *messages.Service
	hub      *realtime.Hub

	mu       sync.Mutex
	stopping bool
	active   sync.WaitGroup
	done     chan struct{}

	streamContext func() context.Context
	canRead       func(context.Context, string, string) (bool, error)
}

func NewHandler(
	appCtx context.Context,
	logger *slog.Logger,
	tokens *auth.JWT,
	messageService *messages.Service,
	hub *realtime.Hub,
) *Handler {
	ctx, stop := context.WithCancel(appCtx)
	return &Handler{
		appCtx:   ctx,
		stop:     stop,
		logger:   logger,
		tokens:   tokens,
		messages: messageService,
		hub:      hub,
		done:     make(chan struct{}),
	}
}

func (h *Handler) UseBroker(
	streamContext func() context.Context,
	canRead func(context.Context, string, string) (bool, error),
) {
	h.streamContext = streamContext
	h.canRead = canRead
}

func (h *Handler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if !h.begin() {
		httpx.RespondError(
			h.logger,
			w,
			r,
			"ws.connect",
			&apperr.Error{
				Kind:    apperr.Unavailable,
				Code:    "server_stopping",
				Message: "server is stopping",
			},
		)
		return
	}
	defer h.active.Done()

	ctx, cancel := context.WithCancel(r.Context())
	defer cancel()

	if h.streamContext != nil {
		stream := h.streamContext()
		if stream == nil || stream.Err() != nil {
			httpx.RespondError(h.logger, w, r, "ws.connect", &apperr.Error{
				Kind: apperr.Unavailable, Code: "realtime_unavailable",
				Message: "realtime is reconnecting",
			})
			return
		}

		stop := context.AfterFunc(stream, cancel)
		defer stop()
	}

	stopShutdown := context.AfterFunc(h.appCtx, cancel)
	defer stopShutdown()

	conn, err := websocket.Accept(w, r, nil)
	if err != nil {
		return
	}
	defer conn.CloseNow()

	conn.SetReadLimit(16 * 1024)

	authCtx, cancelAuth := context.WithTimeout(ctx, 5*time.Second)
	defer cancelAuth()

	var hello clientFrame
	if err := wsjson.Read(authCtx, conn, &hello); err != nil {
		_ = conn.Close(websocket.StatusPolicyViolation, "authentication required")
		return
	}

	if hello.Type != "auth" {
		_ = conn.Close(websocket.StatusPolicyViolation, "authentication required")
		return
	}
	userID, err := h.tokens.Parse(hello.Token)
	if err != nil {
		_ = conn.Close(statusAccessTokenInvalid, "access token invalid")
		return
	}

	chatID := strings.ToLower(r.PathValue("chatID"))

	events, unsubscribe := h.hub.Subscribe(
		chatID,
		userID,
		cancel,
	)
	defer unsubscribe()

	_, err = h.messages.History(authCtx, userID, messages.HistoryQuery{
		ChatID: chatID,
		Limit:  1,
	})
	if err != nil {
		code := websocket.StatusInternalError
		description := apperr.Describe(err)
		if description.Kind == apperr.NotFound || description.Kind == apperr.Validation {
			code = websocket.StatusPolicyViolation
		}
		requestID, _ := httpx.RequestID(r.Context())
		apperr.Log(h.logger, "ws.connect", err, "request_id", requestID, "chat_id", chatID)
		_ = conn.Close(code, "chat unavailable")
		return
	}

	cancelAuth()

	if err := writeFrame(ctx, conn, serverFrame{Type: "ready"}); err != nil {
		return
	}

	replies := make(chan serverFrame, 16)
	readerDone := make(chan struct{})
	go func() {
		defer close(readerDone)
		defer cancel()

		h.readCommands(ctx, conn, userID, chatID, hello.Token, replies)
	}()

	defer func() {
		cancel()
		_ = conn.CloseNow()
		<-readerDone
	}()

	heartbeat := time.NewTicker(30 * time.Second)
	defer heartbeat.Stop()

	for {
		var outgoing serverFrame

		select {
		case <-ctx.Done():
			_ = conn.Close(websocket.StatusGoingAway, "connection stopping")
			return

		case event, open := <-events:
			if !open {
				_ = conn.Close(websocket.StatusTryAgainLater, "subscription closed")
				return
			}

			if h.canRead != nil {
				checkCtx, stop := context.WithTimeout(ctx, 3*time.Second)
				allowed, err := h.canRead(checkCtx, chatID, userID)
				stop()

				if err != nil {
					_ = conn.Close(websocket.StatusTryAgainLater, "membership check unavailable")
					return
				}
				if !allowed {
					_ = conn.Close(websocket.StatusPolicyViolation, "chat unavailable")
					return
				}
			}

			switch event.Type {
			case realtime.EventMessageCreated, realtime.EventMessageUpdated:
				outgoing = messageFrame(event.Type, "", userID, event.Message)

			case realtime.EventReadUpdated:
				outgoing = serverFrame{
					Type: event.Type,
					Read: &readStateDTO{
						ChatID:      event.Read.ChatID,
						UserID:      event.Read.UserID,
						LastReadSeq: event.Read.LastReadSeq,
					},
				}

			default:
				continue
			}

		case reply := <-replies:
			outgoing = reply

		case <-heartbeat.C:
			if _, err := h.tokens.Parse(hello.Token); err != nil {
				_ = conn.Close(statusAccessTokenInvalid, "token expired")
				return
			}

			pingCtx, cancelPing := context.WithTimeout(ctx, 10*time.Second)
			err := conn.Ping(pingCtx)
			cancelPing()

			if err != nil {
				return
			}

			continue
		}

		if _, err := h.tokens.Parse(hello.Token); err != nil {
			_ = conn.Close(statusAccessTokenInvalid, "token expired")
			return
		}

		if err := writeFrame(ctx, conn, outgoing); err != nil {
			return
		}
	}
}

func (h *Handler) readCommands(
	ctx context.Context,
	conn *websocket.Conn,
	userID string,
	chatID string,
	token string,
	replies chan<- serverFrame,
) {
	for {
		var command clientFrame
		if err := wsjson.Read(ctx, conn, &command); err != nil {
			return
		}

		if _, err := h.tokens.Parse(token); err != nil {
			_ = conn.Close(statusAccessTokenInvalid, "token expired")
			return
		}

		commandErr := &apperr.Error{
			Kind: apperr.Validation, Code: "invalid_command", Field: "type", Message: "unknown command type",
		}
		if command.Type == "message.send" {
			commandErr.Field = "request_id"
			commandErr.Message = "request_id must contain 1-100 bytes"
		}
		requestID := command.RequestID
		if len(requestID) > 100 {
			requestID = ""
		}
		reply := errorFrame(requestID, commandErr)

		if command.Type == "message.send" &&
			len(command.RequestID) > 0 &&
			len(command.RequestID) <= 100 {
			commandCtx, cancel := context.WithTimeout(ctx, 5*time.Second)
			result, err := h.messages.Send(
				commandCtx,
				userID,
				chatID,
				messages.SendInput{
					ClientMessageID: command.ClientMessageID,
					Body:            command.Body,
					ReplyTo:         command.ReplyTo,
					AttachmentIDs:   command.AttachmentIDs,
				},
			)
			cancel()

			if ctx.Err() != nil {
				return
			}

			if err == nil {
				reply = messageFrame(
					"message.accepted",
					command.RequestID,
					userID,
					result.Message,
				)
			} else {
				reply = errorFrame(command.RequestID, err)
				apperr.Log(h.logger, "ws.message.send", err, "chat_id", chatID, "command_id", command.RequestID)
			}
		} else {
			apperr.Log(h.logger, "ws.command", commandErr, "chat_id", chatID, "command_id", requestID)
		}

		select {
		case replies <- reply:
		case <-ctx.Done():
			return
		}
	}
}

func writeFrame(
	ctx context.Context,
	conn *websocket.Conn,
	frame serverFrame,
) error {
	writeCtx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()

	return wsjson.Write(writeCtx, conn, frame)
}
