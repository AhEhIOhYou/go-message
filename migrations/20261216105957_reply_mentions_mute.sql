-- +goose Up
ALTER TABLE messages
    ADD COLUMN reply_to uuid,
    ADD COLUMN mentioned_user_ids uuid[] NOT NULL DEFAULT '{}',
    ADD CONSTRAINT messages_chat_id_id_unique UNIQUE (chat_id, id),
    ADD CONSTRAINT messages_reply_same_chat
        FOREIGN KEY (chat_id, reply_to) REFERENCES messages (chat_id, id);

ALTER TABLE chat_members
    ADD COLUMN muted boolean NOT NULL DEFAULT false;