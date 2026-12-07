-- +goose Up
ALTER TABLE messages
    ADD COLUMN client_message_id uuid;

ALTER TABLE messages
    ADD CONSTRAINT messages_client_message_unique
    UNIQUE (chat_id, author_id, client_message_id);

-- +goose Down
ALTER TABLE messages
    DROP CONSTRAINT messages_client_message_unique;

ALTER TABLE messages
    DROP COLUMN client_message_id;
