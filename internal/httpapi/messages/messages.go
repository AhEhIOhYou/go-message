package messageshttp

import (
	"context"
	"log/slog"
	"net/http"
	"slices"
	"time"

	"github.com/AhEhIOhYou/go-message/internal/attachments"
	"github.com/AhEhIOhYou/go-message/internal/httpapi/httpx"
	"github.com/AhEhIOhYou/go-message/internal/messages"
)

type MessageService interface {
	Send(
		context.Context,
		string,
		string,
		messages.SendInput,
	) (messages.SendResult, error)

	History(
		context.Context,
		string,
		messages.HistoryQuery,
	) (messages.HistoryPage, error)

	MarkRead(
		context.Context,
		string, string, string,
	) (int64, error)

	Edit(
		context.Context,
		string, string, string, string,
	) (messages.Message, error)

	Delete(
		context.Context,
		string, string, string,
	) error

	SetReaction(context.Context, string, string, string, string, bool) (messages.Message, error)
}

type MessageResponse struct {
	ID               string                 `json:"id"`
	ChatID           string                 `json:"chat_id"`
	AuthorID         string                 `json:"author_id"`
	ClientMessageID  string                 `json:"client_message_id,omitempty"`
	Body             string                 `json:"body"`
	CreatedAt        time.Time              `json:"created_at"`
	EditedAt         *time.Time             `json:"edited_at,omitempty"`
	DeletedAt        *time.Time             `json:"deleted_at,omitempty"`
	Version          int64                  `json:"version"`
	Seq              int64                  `json:"seq"`
	Reply            *messages.ReplyPreview `json:"reply,omitempty"`
	MentionedUserIDs []string               `json:"mentioned_user_ids,omitempty"`
	Reactions        []reactionResponse     `json:"reactions"`
	Attachments      []attachments.File     `json:"attachments"`
}

type reactionResponse struct {
	Kind  string `json:"kind"`
	Count int    `json:"count"`
	Mine  bool   `json:"mine"`
}

func SendMessage(
	logger *slog.Logger,
	service MessageService,
) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		authorID, ok := httpx.UserID(r.Context())
		if !ok || authorID == "" {
			httpx.Unauthorized(logger, w, r)
			return
		}

		var request struct {
			ClientMessageID string   `json:"client_message_id"`
			Body            string   `json:"body"`
			ReplyTo         string   `json:"reply_to"`
			AttachmentIDs   []string `json:"attachment_ids"`
		}

		if err := httpx.DecodeJSON(w, r, &request); err != nil {
			httpx.RespondDecodeError(logger, w, r, err)
			return
		}

		ctx, cancel := context.WithTimeout(r.Context(), 5*time.Second)
		defer cancel()

		result, err := service.Send(
			ctx,
			authorID,
			r.PathValue("chatID"),
			messages.SendInput{
				ClientMessageID: request.ClientMessageID,
				Body:            request.Body,
				ReplyTo:         request.ReplyTo,
				AttachmentIDs:   request.AttachmentIDs,
			},
		)

		if err != nil {
			httpx.RespondError(logger, w, r, "messages.send", err)
			return
		}

		status := http.StatusOK
		if result.Created {
			status = http.StatusCreated
		}

		httpx.RespondJSON(logger, w, r, status, ToMessageResponse(result.Message, authorID))
	}
}

func ToMessageResponse(m messages.Message, viewerID string) MessageResponse {
	reactions := make([]reactionResponse, 0, len(m.Reactions))
	for _, reaction := range m.Reactions {
		reactions = append(reactions, reactionResponse{
			Kind:  reaction.Kind,
			Count: len(reaction.UserIDs),
			Mine:  slices.Contains(reaction.UserIDs, viewerID),
		})
	}

	return MessageResponse{
		ID:               m.ID,
		ChatID:           m.ChatID,
		AuthorID:         m.AuthorID,
		ClientMessageID:  m.ClientMessageID,
		Body:             m.Body,
		CreatedAt:        m.CreatedAt,
		Seq:              m.Seq,
		EditedAt:         m.EditedAt,
		DeletedAt:        m.DeletedAt,
		Version:          m.Version,
		Reply:            m.Reply,
		MentionedUserIDs: m.MentionedUserIDs,
		Reactions:        reactions,
		Attachments:      append([]attachments.File{}, m.Attachments...),
	}
}
