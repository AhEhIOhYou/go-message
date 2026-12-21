package chatspostgres

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/AhEhIOhYou/go-message/internal/chats"
	"github.com/jackc/pgx/v5"
)

func (r *Repository) GetOrCreateDirect(
	ctx context.Context,
	creatorID string,
	peerID string,
) (chats.Chat, error) {
	tx, err := r.pool.BeginTx(ctx, pgx.TxOptions{
		IsoLevel: pgx.ReadCommitted,
	})
	if err != nil {
		return chats.Chat{}, fmt.Errorf("begin direct chat: %w", err)
	}

	defer func() {
		cleanupCtx, cancel := context.WithTimeout(
			context.Background(),
			2*time.Second,
		)
		defer cancel()

		_ = tx.Rollback(cleanupCtx)
	}()

	for _, participant := range []struct {
		id       string
		notFound error
	}{
		{creatorID, chats.ErrCreatorNotFound},
		{peerID, chats.ErrPeerNotFound},
	} {
		var foundID string

		err := tx.QueryRow(ctx, `
			SELECT id::text
			FROM users
			WHERE id = $1::uuid
			FOR KEY SHARE
		`, participant.id).Scan(&foundID)

		if errors.Is(err, pgx.ErrNoRows) {
			return chats.Chat{}, participant.notFound
		}
		if err != nil {
			return chats.Chat{}, fmt.Errorf("check direct participant: %w", err)
		}
	}

	const insertChat = `
		INSERT INTO chats (
			kind,
			created_by,
			direct_user_low_id,
			direct_user_high_id
		)
		VALUES (
			'direct',
			$1::uuid,
			LEAST($1::uuid, $2::uuid),
			GREATEST($1::uuid, $2::uuid)
		)
		ON CONFLICT (direct_user_low_id, direct_user_high_id)
			WHERE kind = 'direct'
		DO NOTHING
		RETURNING
			id::text, kind, COALESCE(title, ''),
			created_by::text, created_at
	`

	var chat chats.Chat

	err = tx.QueryRow(ctx, insertChat, creatorID, peerID).Scan(
		&chat.ID,
		&chat.Kind,
		&chat.Title,
		&chat.CreatedBy,
		&chat.CreatedAt,
	)

	if errors.Is(err, pgx.ErrNoRows) {
		err = tx.QueryRow(ctx, `
			SELECT
				id::text, kind, COALESCE(title, ''),
				created_by::text, created_at
			FROM chats
			WHERE kind = 'direct'
			  AND direct_user_low_id = LEAST($1::uuid, $2::uuid)
			  AND direct_user_high_id = GREATEST($1::uuid, $2::uuid)
		`, creatorID, peerID).Scan(
			&chat.ID,
			&chat.Kind,
			&chat.Title,
			&chat.CreatedBy,
			&chat.CreatedAt,
		)
	}

	if err != nil {
		return chats.Chat{}, fmt.Errorf("get or create direct chat: %w", err)
	}

	_, err = tx.Exec(ctx, `
		INSERT INTO chat_members (chat_id, user_id, role, direct_opened)
		SELECT $1::uuid, participant.user_id, 'member', participant.user_id = $2::uuid
		FROM (VALUES ($2::uuid), ($3::uuid)) AS participant(user_id)
		ORDER BY participant.user_id
		ON CONFLICT (chat_id, user_id) DO UPDATE
		SET direct_opened = true
		WHERE EXCLUDED.direct_opened AND NOT chat_members.direct_opened
	`, chat.ID, creatorID, peerID)
	if err != nil {
		return chats.Chat{}, fmt.Errorf("add direct participants: %w", err)
	}

	if err := tx.Commit(ctx); err != nil {
		return chats.Chat{}, fmt.Errorf("commit direct chat: %w", err)
	}

	return chat, nil
}
