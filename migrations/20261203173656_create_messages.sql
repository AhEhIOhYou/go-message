-- +goose Up
CREATE TABLE messages (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    chat_id uuid NOT NULL REFERENCES chats(id) ON DELETE CASCADE,
    author_id uuid NOT NULL REFERENCES users(id),
    body text NOT NULL,
    created_at timestamptz NOT NULL DEFAULT now(),

    CONSTRAINT messages_body_valid CHECK (
        char_length(body) BETWEEN 1 AND 4000 
        AND btrim(body) <> ''
    )
);

CREATE INDEX messages_chat_history_idx 
    ON messages (chat_id, created_at DESC, id DESC);

-- +goose Down
DROP TABLE messages;
