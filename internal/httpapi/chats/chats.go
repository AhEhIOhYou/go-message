package chatshttp

import (
	"context"
	"log/slog"
	"net/http"
	"time"

	"github.com/AhEhIOhYou/go-message/internal/chats"
	"github.com/AhEhIOhYou/go-message/internal/httpapi/httpx"
)

type ChatService interface {
	CreateGroup(context.Context, string, string) (chats.Chat, error)
	ListForUser(context.Context, string) ([]chats.ChatSummary, error)
	OpenDirect(context.Context, string, string) (chats.Chat, error)
	AddMember(context.Context, string, string, string) error
	RemoveMember(context.Context, string, string, string) error
	ListMembers(context.Context, string, string) ([]chats.ChatParticipant, error)
	RenameGroup(context.Context, string, string, string) error
	GrantAdmin(context.Context, string, string, string) error
}

type chatResponse struct {
	ID        string    `json:"id"`
	Kind      string    `json:"kind"`
	Title     string    `json:"title"`
	CreatedBy string    `json:"created_by"`
	CreatedAt time.Time `json:"created_at"`
}

type chatSummaryResponse struct {
	chatResponse
	MyRole          string                  `json:"my_role"`
	Peer            *chatPeerResponse       `json:"peer"`
	LastMessage     *messagePreviewResponse `json:"last_message"`
	ActivityAt      time.Time               `json:"activity_at"`
	LastReadSeq     int64                   `json:"last_read_seq"`
	UnreadCount     int64                   `json:"unread_count"`
	PeerLastReadSeq *int64                  `json:"peer_last_read_seq"`
}

type chatPeerResponse struct {
	ID          string  `json:"id"`
	Username    *string `json:"username"`
	DisplayName string  `json:"display_name"`
}

type messagePreviewResponse struct {
	ID        string    `json:"id"`
	AuthorID  string    `json:"author_id"`
	Body      string    `json:"body"`
	CreatedAt time.Time `json:"created_at"`
	Seq       int64     `json:"seq"`
}

type participantResponse struct {
	ID          string    `json:"id"`
	Username    *string   `json:"username"`
	DisplayName string    `json:"display_name"`
	Role        string    `json:"role"`
	JoinedAt    time.Time `json:"joined_at"`
	LastReadSeq int64     `json:"last_read_seq"`
}

func CreateGroup(
	logger *slog.Logger,
	service ChatService,
) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		creatorID, ok := httpx.UserID(r.Context())
		if !ok || creatorID == "" {
			httpx.Unauthorized(logger, w, r)
			return
		}

		var request struct {
			Title string `json:"title"`
		}

		if err := httpx.DecodeJSON(w, r, &request); err != nil {
			httpx.RespondDecodeError(logger, w, r, err)
			return
		}

		ctx, cancel := context.WithTimeout(r.Context(), 5*time.Second)
		defer cancel()

		chat, err := service.CreateGroup(ctx, creatorID, request.Title)
		if err != nil {
			httpx.RespondError(logger, w, r, "chats.create_group", err)
			return
		}

		httpx.RespondJSON(logger, w, r, http.StatusCreated, map[string]any{
			"id":         chat.ID,
			"kind":       chat.Kind,
			"title":      chat.Title,
			"created_by": chat.CreatedBy,
			"created_at": chat.CreatedAt,
		})
	}
}

func ListChats(
	logger *slog.Logger,
	service ChatService,
) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		userID, ok := httpx.UserID(r.Context())
		if !ok || userID == "" {
			httpx.Unauthorized(logger, w, r)
			return
		}

		ctx, cancel := context.WithTimeout(r.Context(), 5*time.Second)
		defer cancel()

		result, err := service.ListForUser(ctx, userID)
		if err != nil {
			httpx.RespondError(logger, w, r, "chats.list", err)
			return
		}

		items := make([]chatSummaryResponse, 0, len(result))

		for _, chat := range result {
			item := chatSummaryResponse{
				chatResponse: chatResponse{
					ID:        chat.ID,
					Kind:      chat.Kind,
					Title:     chat.Title,
					CreatedBy: chat.CreatedBy,
					CreatedAt: chat.CreatedAt,
				},
				MyRole:          chat.MyRole,
				ActivityAt:      chat.ActivityAt,
				LastReadSeq:     chat.LastReadSeq,
				UnreadCount:     chat.UnreadCount,
				PeerLastReadSeq: chat.PeerLastReadSeq,
			}

			if peer := chat.Peer; peer != nil {
				item.Peer = &chatPeerResponse{
					ID:          peer.ID,
					Username:    peer.Username,
					DisplayName: peer.DisplayName,
				}
			}

			if last := chat.LastMessage; last != nil {
				item.LastMessage = &messagePreviewResponse{
					ID:        last.ID,
					AuthorID:  last.AuthorID,
					Body:      last.Body,
					CreatedAt: last.CreatedAt,
					Seq:       last.Seq,
				}
			}

			items = append(items, item)
		}

		w.Header().Set("Cache-Control", "no-store")

		httpx.RespondJSON(logger, w, r, http.StatusOK,
			map[string]any{"items": items})
	}
}

func ListMembers(logger *slog.Logger, service ChatService) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		actorID, ok := httpx.UserID(r.Context())
		if !ok || actorID == "" {
			httpx.Unauthorized(logger, w, r)
			return
		}

		ctx, cancel := context.WithTimeout(r.Context(), 5*time.Second)
		defer cancel()

		members, err := service.ListMembers(ctx, actorID, r.PathValue("chatID"))
		if err != nil {
			httpx.RespondError(logger, w, r, "chats.list_members", err)
			return
		}

		items := make([]participantResponse, 0, len(members))
		for _, member := range members {
			items = append(items, participantResponse{
				ID:          member.ID,
				Username:    member.Username,
				DisplayName: member.DisplayName,
				Role:        member.Role,
				JoinedAt:    member.JoinedAt,
				LastReadSeq: member.LastReadSeq,
			})
		}

		w.Header().Set("Cache-Control", "no-store")
		httpx.RespondJSON(logger, w, r, http.StatusOK,
			map[string]any{"items": items})
	}
}

func RenameGroup(logger *slog.Logger, service ChatService) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		actorID, ok := httpx.UserID(r.Context())
		if !ok || actorID == "" {
			httpx.Unauthorized(logger, w, r)
			return
		}

		var input struct {
			Title string `json:"title"`
		}
		if err := httpx.DecodeJSON(w, r, &input); err != nil {
			httpx.RespondDecodeError(logger, w, r, err)
			return
		}

		ctx, cancel := context.WithTimeout(r.Context(), 5*time.Second)
		defer cancel()

		if err := service.RenameGroup(ctx, actorID, r.PathValue("chatID"), input.Title); err != nil {
			httpx.RespondError(logger, w, r, "chats.rename_group", err)
			return
		}

		w.WriteHeader(http.StatusNoContent)
	}
}

func GrantAdmin(logger *slog.Logger, service ChatService) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		actorID, ok := httpx.UserID(r.Context())
		if !ok || actorID == "" {
			httpx.Unauthorized(logger, w, r)
			return
		}

		ctx, cancel := context.WithTimeout(r.Context(), 5*time.Second)
		defer cancel()

		err := service.GrantAdmin(ctx, actorID, r.PathValue("chatID"), r.PathValue("userID"))
		if err != nil {
			httpx.RespondError(logger, w, r, "chats.grant_admin", err)
			return
		}

		w.WriteHeader(http.StatusNoContent)
	}
}
