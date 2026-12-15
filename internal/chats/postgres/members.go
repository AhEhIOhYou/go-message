package chatspostgres

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/AhEhIOhYou/go-message/internal/chats"
	"github.com/jackc/pgx/v5"
)

func (r *Repository) AddMember(
	ctx context.Context,
	actorID, chatID, userID string,
) error {
	return r.changeMember(ctx, actorID, chatID, userID, false)
}

func (r *Repository) RemoveMember(
	ctx context.Context,
	actorID, chatID, userID string,
) error {
	return r.changeMember(ctx, actorID, chatID, userID, false)
}

func (r *Repository) changeMember(
	ctx context.Context,
	actorID, chatID, userID string,
	remove bool,
) error {
	tx, err := r.pool.BeginTx(ctx, pgx.TxOptions{
		IsoLevel: pgx.ReadCommitted,
	})
	if err != nil {
		return fmt.Errorf("begin membership change: %w", err)
	}

	defer func() {
		cleanupCtx, cancel := context.WithTimeout(
			context.Background(),
			2*time.Second,
		)
		defer cancel()

		_ = tx.Rollback(cleanupCtx)
	}()

	var kind string

	err = tx.QueryRow(ctx, `
		SELECT kind
		FROM chats
		WHERE id = $1::uuid
		FOR NO KEY UPDATE
	`, chatID).Scan(&kind)

	if errors.Is(err, pgx.ErrNoRows) {
		return chats.ErrGroupUnavailable
	}
	if err != nil {
		return fmt.Errorf("lock chat for membership change: %w", err)
	}

	var actorRole string

	err = tx.QueryRow(ctx, `
		SELECT role
		FROM chat_members
		WHERE chat_id = $1::uuid
		  AND user_id = $2::uuid
	`, chatID, actorID).Scan(&actorRole)

	if errors.Is(err, pgx.ErrNoRows) {
		return chats.ErrGroupUnavailable
	}
	if err != nil {
		return fmt.Errorf("read actor membership: %w", err)
	}

	if kind != "group" {
		return chats.ErrGroupRequired
	}

	if actorRole != "admin" {
		return chats.ErrAdminRequired
	}

	if remove {
		var targetRole string

		err = tx.QueryRow(ctx, `
			SELECT role
			FROM chat_members
			WHERE chat_id = $1::uuid
			  AND user_id = $2::uuid
		`, chatID, userID).Scan(&targetRole)

		if err != nil && !errors.Is(err, pgx.ErrNoRows) {
			return fmt.Errorf("read target membership: %w", err)
		}

		if err == nil && targetRole == "admin" {
			var adminCount int

			err = tx.QueryRow(ctx, `
				SELECT count(*)
				FROM chat_members
				WHERE chat_id = $1::uuid
				  AND role = 'admin'
			`, chatID).Scan(&adminCount)
			if err != nil {
				return fmt.Errorf("count group administrators: %w", err)
			}

			if adminCount <= 1 {
				return chats.ErrLastAdmin
			}
		}

		_, err = tx.Exec(ctx, `
			DELETE FROM chat_members
			WHERE chat_id = $1::uuid
			  AND user_id = $2::uuid
		`, chatID, userID)
	} else {
		var foundID string

		err = tx.QueryRow(ctx, `
			SELECT id::text
			FROM users
			WHERE id = $1::uuid
			FOR KEY SHARE
		`, userID).Scan(&foundID)

		if errors.Is(err, pgx.ErrNoRows) {
			return chats.ErrPeerNotFound
		}
		if err != nil {
			return fmt.Errorf("find new group member: %w", err)
		}

		_, err = tx.Exec(ctx, `
			INSERT INTO chat_members (chat_id, user_id, role)
			VALUES ($1::uuid, $2::uuid, 'member')
			ON CONFLICT (chat_id, user_id) DO NOTHING
		`, chatID, userID)
	}

	if err != nil {
		return fmt.Errorf("change group member: %w", err)
	}

	if err := tx.Commit(ctx); err != nil {
		return fmt.Errorf("commit membership change: %w", err)
	}

	return nil
}
