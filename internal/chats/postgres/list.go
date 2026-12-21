package chatspostgres

import (
	"context"
	"fmt"
	"time"

	"github.com/AhEhIOhYou/go-message/internal/chats"
	"github.com/AhEhIOhYou/go-message/internal/users"
)

func (r *Repository) ListForUser(
	ctx context.Context,
	userID string,
) ([]chats.ChatSummary, error) {
	const query = `
		SELECT
			c.id::text, c.kind, COALESCE(c.title, ''),
			c.created_by::text, c.created_at, mine.role,
			peer.id::text, peer.username, peer.display_name,
			last.id::text, last.author_id::text, last.body, last.created_at,
			COALESCE(last.created_at, c.created_at) AS activity_at,
			last.seq,
			mine.last_read_seq,
			(
				SELECT count(*)
				FROM messages AS unread
				WHERE unread.chat_id = c.id
				AND unread.seq > mine.last_read_seq
				AND unread.author_id <> mine.user_id
				AND unread.deleted_at IS NULL
			) AS unread_count,
			peer_member.last_read_seq,
				mine.muted,
				EXISTS (
					SELECT 1
					FROM messages AS mention
					WHERE mention.chat_id = c.id
					AND mention.seq > mine.last_read_seq
					AND mention.author_id <> mine.user_id
					AND mention.deleted_at IS NULL
					AND mine.user_id = ANY(mention.mentioned_user_ids)
				) AS has_unread_mention
		FROM chat_members AS mine
		JOIN chats AS c ON c.id = mine.chat_id
		LEFT JOIN users AS peer ON c.kind = 'direct' AND peer.id = CASE
			WHEN c.direct_user_low_id = mine.user_id THEN c.direct_user_high_id
			ELSE c.direct_user_low_id
		END
		LEFT JOIN chat_members AS peer_member
			ON peer_member.chat_id = c.id AND peer_member.user_id = peer.id
		LEFT JOIN LATERAL (
			SELECT id, author_id, body, created_at, seq
			FROM messages
			WHERE chat_id = c.id AND deleted_at IS NULL
			ORDER BY seq DESC
			LIMIT 1
		) AS last ON true
		WHERE mine.user_id = $1::uuid
			AND (c.kind <> 'direct' OR c.created_by = mine.user_id OR mine.direct_opened OR c.last_message_seq > 0)
		ORDER BY activity_at DESC, c.id DESC
	`

	rows, err := r.pool.Query(ctx, query, userID)
	if err != nil {
		return nil, fmt.Errorf("query user chats: %w", err)
	}

	defer rows.Close()

	result := make([]chats.ChatSummary, 0)

	for rows.Next() {
		var item chats.ChatSummary
		var peerID, peerUsername, peerName *string
		var lastID, lastAuthorID, lastBody *string
		var lastCreatedAt *time.Time
		var lastSeq *int64

		if err := rows.Scan(
			&item.ID, &item.Kind, &item.Title, &item.CreatedBy,
			&item.CreatedAt, &item.MyRole,
			&peerID, &peerUsername, &peerName,
			&lastID, &lastAuthorID, &lastBody, &lastCreatedAt,
			&item.ActivityAt,
			&lastSeq,
			&item.LastReadSeq,
			&item.UnreadCount,
			&item.PeerLastReadSeq,
			&item.Muted,
			&item.HasUnreadMention,
		); err != nil {
			return nil, fmt.Errorf("scan chat summary: %w", err)
		}

		if peerID != nil {
			item.Peer = &users.PublicProfile{
				ID:          *peerID,
				Username:    peerUsername,
				DisplayName: *peerName,
			}
		}

		if lastID != nil {
			item.LastMessage = &chats.MessagePreview{
				ID:        *lastID,
				AuthorID:  *lastAuthorID,
				Body:      *lastBody,
				CreatedAt: *lastCreatedAt,
				Seq:       *lastSeq,
			}
		}

		result = append(result, item)
	}

	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("read user chats: %w", err)
	}

	return result, nil
}
