package wshttp

import (
	"time"

	"github.com/AhEhIOhYou/go-message/internal/apperr"
	"github.com/AhEhIOhYou/go-message/internal/messages"
)

type clientFrame struct {
	Type            string `json:"type"`
	Token           string `json:"token"`
	RequestID       string `json:"request_id"`
	ClientMessageID string `json:"client_message_id"`
	Body            string `json:"body"`
}

type serverFrame struct {
	Type       string        `json:"type"`
	RequestID  string        `json:"request_id,omitempty"`
	Code       string        `json:"code,omitempty"`
	Error      string        `json:"error,omitempty"`
	Field      string        `json:"field,omitempty"`
	Message    *messageDTO   `json:"message,omitempty"`
	Read       *readStateDTO `json:"read,omitempty"`
	RetryAfter int           `json:"retry_after,omitempty"`
}

func errorFrame(requestID string, err error) serverFrame {
	description := apperr.Describe(err)
	return serverFrame{
		Type: "error", RequestID: requestID,
		Code: description.Code, Error: description.Message, Field: description.Field,
		RetryAfter: description.RetryAfterSeconds,
	}
}

type messageDTO struct {
	ID              string     `json:"id"`
	ChatID          string     `json:"chat_id"`
	AuthorID        string     `json:"author_id"`
	ClientMessageID string     `json:"client_message_id,omitempty"`
	Body            string     `json:"body"`
	CreatedAt       time.Time  `json:"created_at"`
	EditedAt        *time.Time `json:"edited_at,omitempty"`
	DeletedAt       *time.Time `json:"deleted_at,omitempty"`
	Version         int64      `json:"version"`
	Seq             int64      `json:"seq"`
}

type readStateDTO struct {
	ChatID      string `json:"chat_id"`
	UserID      string `json:"user_id"`
	LastReadSeq int64  `json:"last_read_seq"`
}

func messageFrame(kind, requestID string, message messages.Message) serverFrame {
	return serverFrame{
		Type:      kind,
		RequestID: requestID,
		Message: &messageDTO{
			ID:              message.ID,
			ChatID:          message.ChatID,
			AuthorID:        message.AuthorID,
			ClientMessageID: message.ClientMessageID,
			Body:            message.Body,
			CreatedAt:       message.CreatedAt,
			EditedAt:        message.EditedAt,
			DeletedAt:       message.DeletedAt,
			Version:         message.Version,
			Seq:             message.Seq,
		},
	}
}
