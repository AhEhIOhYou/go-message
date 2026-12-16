-- +goose Up
ALTER TABLE messages DROP CONSTRAINT messages_body_valid;
ALTER TABLE messages ADD CONSTRAINT messages_body_valid CHECK (
    body = '' OR (char_length(body) BETWEEN 1 AND 4000 AND btrim(body) <> '')
);

CREATE TABLE message_attachments (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    chat_id uuid NOT NULL REFERENCES chats(id) ON DELETE CASCADE,
    uploader_id uuid NOT NULL REFERENCES users(id),
    message_id uuid,
    position smallint,
    name text NOT NULL,
    content_type text,
    size_bytes bigint CHECK (size_bytes BETWEEN 1 AND 10485760),
    created_at timestamptz NOT NULL DEFAULT now(),
    FOREIGN KEY (chat_id, message_id)
        REFERENCES messages(chat_id, id) ON DELETE CASCADE,
    UNIQUE (message_id, position),
    CHECK ((size_bytes IS NULL) = (content_type IS NULL)),
    CHECK ((message_id IS NULL) = (position IS NULL)),
    CHECK (position BETWEEN 1 AND 4),
    CHECK (message_id IS NULL OR size_bytes IS NOT NULL)
);

CREATE INDEX message_attachments_pending_idx
    ON message_attachments (created_at) WHERE message_id IS NULL;

-- +goose Down
ALTER TABLE messages DROP CONSTRAINT messages_body_valid;
ALTER TABLE messages ADD CONSTRAINT messages_body_valid CHECK (
    char_length(body) BETWEEN 1 AND 4000 AND btrim(body) <> ''
);
DROP TABLE message_attachments;