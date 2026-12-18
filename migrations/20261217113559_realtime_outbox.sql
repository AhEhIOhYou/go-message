-- +goose Up
CREATE TABLE realtime_outbox (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    payload jsonb NOT NULL,
    created_at timestamptz NOT NULL DEFAULT now(),
    published_at timestamptz
);

CREATE INDEX realtime_outbox_pending_idx
    ON realtime_outbox (created_at, id) WHERE published_at IS NULL;

-- +goose Down
DROP TABLE realtime_outbox;