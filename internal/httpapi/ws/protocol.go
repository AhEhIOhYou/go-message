package wshttp

import (
	"github.com/AhEhIOhYou/go-message/internal/apperr"
	messageshttp "github.com/AhEhIOhYou/go-message/internal/httpapi/messages"
	"github.com/AhEhIOhYou/go-message/internal/messages"
)

type clientFrame struct {
	Type            string   `json:"type"`
	Token           string   `json:"token"`
	RequestID       string   `json:"request_id"`
	ClientMessageID string   `json:"client_message_id"`
	Body            string   `json:"body"`
	ReplyTo         string   `json:"reply_to"`
	AttachmentIDs   []string `json:"attachment_ids"`
}

type serverFrame struct {
	Type       string                        `json:"type"`
	RequestID  string                        `json:"request_id,omitempty"`
	Code       string                        `json:"code,omitempty"`
	Error      string                        `json:"error,omitempty"`
	Field      string                        `json:"field,omitempty"`
	Message    *messageshttp.MessageResponse `json:"message,omitempty"`
	Read       *readStateDTO                 `json:"read,omitempty"`
	RetryAfter int                           `json:"retry_after,omitempty"`
}

func errorFrame(requestID string, err error) serverFrame {
	description := apperr.Describe(err)
	return serverFrame{
		Type: "error", RequestID: requestID,
		Code: description.Code, Error: description.Message, Field: description.Field,
		RetryAfter: description.RetryAfterSeconds,
	}
}

type readStateDTO struct {
	ChatID      string `json:"chat_id"`
	UserID      string `json:"user_id"`
	LastReadSeq int64  `json:"last_read_seq"`
}

func messageFrame(kind, requestID, viewerID string, message messages.Message) serverFrame {
	payload := messageshttp.ToMessageResponse(message, viewerID)
	return serverFrame{
		Type:      kind,
		RequestID: requestID,
		Message:   &payload,
	}
}
