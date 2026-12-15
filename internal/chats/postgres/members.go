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
	return r.changeMember(ctx, actorID, chatID, userID, true)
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

	if err := requireGroupAdmin(ctx, tx, chatID, actorID); err != nil {
		return err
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

func (r *Repository) ListMembers(
	ctx context.Context,
	actorID, chatID string,
) ([]chats.ChatParticipant, error) {
	rows, err := r.pool.Query(ctx, `
		SELECT u.id::text, u.username, u.display_name,
			member.role, member.joined_at, member.last_read_seq
		FROM chat_members AS viewer
		JOIN chats AS c ON c.id = viewer.chat_id AND c.kind = 'group'
		JOIN chat_members AS member ON member.chat_id = c.id
		JOIN users AS u ON u.id = member.user_id
		WHERE viewer.chat_id = $1::uuid
		  AND viewer.user_id = $2::uuid
		ORDER BY (member.role = 'admin') DESC,
		         member.joined_at, member.user_id
	`, chatID, actorID)
	if err != nil {
		return nil, fmt.Errorf("query group members: %w", err)
	}
	defer rows.Close()

	items := make([]chats.ChatParticipant, 0)
	for rows.Next() {
		var item chats.ChatParticipant
		if err := rows.Scan(
			&item.ID, &item.Username, &item.DisplayName,
			&item.Role, &item.JoinedAt, &item.LastReadSeq,
		); err != nil {
			return nil, fmt.Errorf("scan group member: %w", err)
		}
		items = append(items, item)
	}

	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("read group members: %w", err)
	}
	if len(items) == 0 {
		return nil, chats.ErrGroupUnavailable
	}

	return items, nil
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
