-- +goose Up
ALTER TABLE message_attachments
    ADD COLUMN storage text NOT NULL DEFAULT 'disk' CHECK (storage IN ('disk', 's3'));

-- +goose Down
ALTER TABLE message_attachments DROP COLUMN storage;
