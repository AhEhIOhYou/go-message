-- +goose Up
ALTER TABLE chats
    ADD COLUMN last_message_seq bigint NOT NULL DEFAULT 0;

ALTER TABLE chat_members
    ADD COLUMN last_read_seq bigint NOT NULL DEFAULT 0;

ALTER TABLE messages
    ADD COLUMN seq bigint;

WITH ranked AS (
    SELECT id, row_number() OVER (
        PARTITION BY chat_id
        ORDER BY created_at, id
    ) AS seq
    FROM messages
)
UPDATE messages AS m
SET seq = ranked.seq
FROM ranked
WHERE ranked.id = m.id;

UPDATE chats AS c
SET last_message_seq = stats.max_seq
FROM (
    SELECT chat_id, max(seq) AS max_seq
    FROM messages
    GROUP BY chat_id
) AS stats
WHERE stats.chat_id = c.id;

ALTER TABLE messages
    ALTER COLUMN seq SET NOT NULL,
    ADD CONSTRAINT messages_chat_seq_unique UNIQUE (chat_id, seq);

-- +goose Down
ALTER TABLE messages DROP COLUMN seq;
ALTER TABLE chat_members DROP COLUMN last_read_seq;
ALTER TABLE chats DROP COLUMN last_message_seq;