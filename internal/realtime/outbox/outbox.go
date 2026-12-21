package outbox

import (
	"context"
	"encoding/json"
	"errors"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

type Event struct {
	Type      string `json:"type"`
	ChatID    string `json:"chat_id"`
	MessageID string `json:"message_id"`
}

func Enqueue(ctx context.Context, tx pgx.Tx, event Event) error {
	_, err := tx.Exec(ctx, `
		INSERT INTO realtime_outbox (payload) VALUES ($1)
	`, event)
	return err
}

func PublishOne(
	ctx context.Context,
	pool *pgxpool.Pool,
	publish func(context.Context, string, []byte) error,
) (bool, error) {
	var sent bool
	err := pgx.BeginFunc(ctx, pool, func(tx pgx.Tx) error {
		var id string
		var payload json.RawMessage

		err := tx.QueryRow(ctx, `
			SELECT id::text, payload
			FROM realtime_outbox
			WHERE published_at IS NULL
			ORDER BY created_at, id
			LIMIT 1
			FOR UPDATE SKIP LOCKED
		`).Scan(&id, &payload)
		if errors.Is(err, pgx.ErrNoRows) {
			return nil
		}
		if err != nil {
			return err
		}

		if err := publish(ctx, id, payload); err != nil {
			return err
		}

		_, err = tx.Exec(ctx, `
			UPDATE realtime_outbox
			SET published_at = now()
			WHERE id = $1::uuid
		`, id)
		sent = err == nil
		return err
	})
	return sent && err == nil, err
}
