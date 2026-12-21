-- +goose Up
ALTER TABLE auth_sessions
    ADD COLUMN id uuid NOT NULL
    DEFAULT gen_random_uuid() UNIQUE;

CREATE TABLE push_subscriptions (
    endpoint text PRIMARY KEY
        CHECK (octet_length(endpoint) BETWEEN 1 AND 2048),

    session_id uuid NOT NULL
        REFERENCES auth_sessions(id) ON DELETE CASCADE,

    p256dh text NOT NULL,
    auth_key text NOT NULL,

    created_at timestamptz NOT NULL DEFAULT now(),
    updated_at timestamptz NOT NULL DEFAULT now()
);

CREATE INDEX push_subscriptions_session_idx
    ON push_subscriptions(session_id);

-- +goose Down
DROP TABLE push_subscriptions;

ALTER TABLE auth_sessions DROP COLUMN id;