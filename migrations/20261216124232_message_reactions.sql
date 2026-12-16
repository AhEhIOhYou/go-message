-- +goose Up
CREATE TABLE message_reactions (
    message_id uuid NOT NULL REFERENCES messages (id) ON DELETE CASCADE,
    user_id uuid NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    kind text NOT NULL,
    PRIMARY KEY (message_id, kind, user_id),
    CONSTRAINT message_reactions_kind_valid
        CHECK (kind IN ('like', 'laugh', 'heart', 'wow', 'sad', 'angry'))
);

-- +goose Down
DROP TABLE message_reactions;
