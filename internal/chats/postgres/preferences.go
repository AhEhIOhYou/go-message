package chatspostgres

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/AhEhIOhYou/go-message/internal/chats"
	"github.com/jackc/pgx/v5"
)

func (r *Repository) SetMuted(ctx context.Context, userID, chatID string, muted bool) error {
	result, err := r.pool.Exec(ctx, `
		UPDATE chat_members SET muted = $3
		WHERE user_id = $1::uuid AND chat_id = $2::uuid
	`, userID, chatID, muted)
	if err != nil {
		return fmt.Errorf("set chat mute: %w", err)
	}
	if result.RowsAffected() == 0 {
		return chats.ErrChatNotFound
	}

	return nil
}

func (r *Repository) RenameGroup(ctx context.Context, actorID, chatID, title string) error {
	return r.updateGroup(ctx, actorID, chatID, func(tx pgx.Tx) error {
		_, err := tx.Exec(ctx, `
			UPDATE chats SET title = $2 WHERE id = $1::uuid
		`, chatID, title)
		if err != nil {
			return fmt.Errorf("rename group: %w", err)
		}
		return nil
	})
}

func (r *Repository) GrantAdmin(ctx context.Context, actorID, chatID, targetID string) error {
	return r.updateGroup(ctx, actorID, chatID, func(tx pgx.Tx) error {
		result, err := tx.Exec(ctx, `
			UPDATE chat_members SET role = 'admin'
			WHERE chat_id = $1::uuid AND user_id = $2::uuid
		`, chatID, targetID)
		if err != nil {
			return fmt.Errorf("grant group admin: %w", err)
		}
		if result.RowsAffected() == 0 {
			return chats.ErrMemberNotFound
		}
		return nil
	})
}

func (r *Repository) updateGroup(
	ctx context.Context,
	actorID, chatID string,
	apply func(pgx.Tx) error,
) error {
	tx, err := r.pool.BeginTx(ctx, pgx.TxOptions{
		IsoLevel: pgx.ReadCommitted,
	})
	if err != nil {
		return fmt.Errorf("begin group update: %w", err)
	}

	defer func() {
		cleanupCtx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
		defer cancel()
		_ = tx.Rollback(cleanupCtx)
	}()

	if err := requireGroupAdmin(ctx, tx, chatID, actorID); err != nil {
		return err
	}
	if err := apply(tx); err != nil {
		return err
	}
	if err := tx.Commit(ctx); err != nil {
		return fmt.Errorf("commit group update: %w", err)
	}

	return nil
}

func requireGroupAdmin(
	ctx context.Context,
	tx pgx.Tx,
	chatID, actorID string,
) error {
	var kind string
	err := tx.QueryRow(ctx, `
		SELECT kind
		FROM chats
		WHERE id = $1::uuid
		FOR NO KEY UPDATE
	`, chatID).Scan(&kind)
	if errors.Is(err, pgx.ErrNoRows) {
		return chats.ErrGroupUnavailable
	}
	if err != nil {
		return fmt.Errorf("lock group for update: %w", err)
	}

	var role string
	err = tx.QueryRow(ctx, `
		SELECT role
		FROM chat_members
		WHERE chat_id = $1::uuid AND user_id = $2::uuid
	`, chatID, actorID).Scan(&role)
	if errors.Is(err, pgx.ErrNoRows) {
		return chats.ErrGroupUnavailable
	}
	if err != nil {
		return fmt.Errorf("read actor membership: %w", err)
	}

	if kind != "group" {
		return chats.ErrGroupRequired
	}
	if role != "admin" {
		return chats.ErrAdminRequired
	}
	return nil
}
