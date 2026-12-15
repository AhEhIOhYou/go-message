-- +goose Up
ALTER TABLE messages
    ADD COLUMN edited_at timestamptz,
    ADD COLUMN deleted_at timestamptz,
    ADD COLUMN version bigint NOT NULL DEFAULT 1,
    ADD COLUMN original_body_hash bytea;

-- +goose Down
ALTER TABLE messages
    DROP COLUMN original_body_hash,
    DROP COLUMN version,
    DROP COLUMN deleted_at,
    DROP COLUMN edited_at;