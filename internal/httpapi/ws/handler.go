package wshttp

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"strings"
	"time"

	"github.com/AhEhIOhYou/go-message/internal/auth"
	"github.com/AhEhIOhYou/go-message/internal/messages"
	"github.com/AhEhIOhYou/go-message/internal/realtime"
	"github.com/coder/websocket"
	"github.com/coder/websocket/wsjson"
)

type Handler struct {
	appCtx   context.Context
	logger   *slog.Logger
	tokens   *auth.JWT
	messages *messages.Service
	hub      *realtime.Hub
}

func NewHandler(
	appCtx context.Context,
	logger *slog.Logger,
	tokens *auth.JWT,
	messageService *messages.Service,
	hub *realtime.Hub,
) *Handler {
	return &Handler{
		appCtx:   appCtx,
		logger:   logger,
		tokens:   tokens,
		messages: messageService,
		hub:      hub,
	}
}

func (h *Handler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := context.WithCancel(r.Context())
	defer cancel()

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

	userID, err := h.tokens.Parse(hello.Token)
	if hello.Type != "auth" || err != nil {
		_ = conn.Close(websocket.StatusPolicyViolation, "authentication required")
		return
	}

	chatID := strings.ToLower(r.PathValue("chatID"))

	_, err = h.messages.History(authCtx, userID, messages.HistoryQuery{
		ChatID: chatID,
		Limit:  1,
	})
	if err != nil {
		code := websocket.StatusInternalError

		if errors.Is(err, messages.ErrChatUnavailable) ||
			errors.Is(err, messages.ErrInvalidHistoryQuery) {
			code = websocket.StatusPolicyViolation
		}

		_ = conn.Close(code, "chat unavailable")
		return
	}

	cancelAuth()

	events, unsubscribe := h.hub.Subscribe(chatID)
	defer unsubscribe()

	if err := writeFrame(ctx, conn, serverFrame{Type: "ready"}); err != nil {
		return
	}

	replies := make(chan serverFrame, 16)
	go func() {
		defer cancel()
		h.readCommands(ctx, conn, userID, chatID, hello.Token, replies)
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

			outgoing = messageFrame(event.Type, "", event.Message)

		case reply := <-replies:
			outgoing = reply

		case <-heartbeat.C:
			if _, err := h.tokens.Parse(hello.Token); err != nil {
				_ = conn.Close(websocket.StatusPolicyViolation, "token expired")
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
			_ = conn.Close(websocket.StatusPolicyViolation, "token expired")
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
			_ = conn.Close(websocket.StatusPolicyViolation, "token expired")
			return
		}

		reply := serverFrame{
			Type:      "error",
			RequestID: command.RequestID,
			Code:      "invalid_command",
		}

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
					result.Message,
				)
			} else {
				switch {
				case errors.Is(err, messages.ErrInvalidMessage):
					reply.Code = "invalid_message"

				case errors.Is(err, messages.ErrChatUnavailable):
					reply.Code = "chat_not_found"

				case errors.Is(err, context.DeadlineExceeded):
					reply.Code = "temporarily_unavailable"
				case errors.Is(err, messages.ErrIdempotencyConflict):
					reply.Code = "idempotency_conflict"

				default:
					reply.Code = "internal_error"
					h.logger.Error("websocket send failed",
						"chat_id", chatID,
						"command_id", command.RequestID,
						"error_type", fmt.Sprintf("%T", err),
					)
				}
			}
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
