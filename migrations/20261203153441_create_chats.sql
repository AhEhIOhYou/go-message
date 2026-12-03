-- +goose Up
CREATE TABLE chats (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    kind text NOT NULL,
    title text,
    created_by uuid NOT NULL REFERENCES users(id),
    created_at timestamptz NOT NULL DEFAULT now(),

    direct_user_low_id uuid REFERENCES users(id),
    direct_user_high_id uuid REFERENCES users(id),

    CONSTRAINT chats_kind_valid CHECK (
        kind IN ('direct', 'group')
    ),

    CONSTRAINT chats_shape_valid CHECK (
        (
            kind = 'direct'
            AND title IS NULL
            AND direct_user_low_id IS NOT NULL
            AND direct_user_high_id IS NOT NULL
            AND direct_user_low_id < direct_user_high_id
            AND created_by IN (
                direct_user_low_id,
                direct_user_high_id
            )
        )
        OR
        (
            kind = 'group'
            AND title IS NOT NULL
            AND char_length(btrim(title)) BETWEEN 1 AND 100
            AND direct_user_low_id IS NULL
            AND direct_user_high_id IS NULL
        )
    )
);

CREATE UNIQUE INDEX chats_direct_pair_unique
    ON chats (direct_user_low_id, direct_user_high_id)
    WHERE kind = 'direct';

CREATE TABLE chat_members (
    chat_id uuid NOT NULL REFERENCES chats(id) ON DELETE CASCADE,
    user_id uuid NOT NULL REFERENCES users(id),
    role text NOT NULL DEFAULT 'member',
    joined_at timestamptz NOT NULL DEFAULT now(),

    PRIMARY KEY (chat_id, user_id),

    CONSTRAINT chat_members_role_valid CHECK (
        role IN ('admin', 'member')
    )
);

CREATE INDEX chat_members_user_chats_idx
    ON chat_members (user_id, chat_id);

-- +goose Down
DROP TABLE chat_members;
DROP TABLE chats;