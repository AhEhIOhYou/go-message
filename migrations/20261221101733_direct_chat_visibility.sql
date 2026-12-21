-- +goose Up
ALTER TABLE chat_members
    ADD COLUMN direct_opened boolean NOT NULL DEFAULT false;

-- +goose Down
ALTER TABLE chat_members DROP COLUMN direct_opened;
