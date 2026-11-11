-- +goose Up
CREATE TABLE users (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    email text NOT NULL,
    password_hash text NOT NULL,
    display_name text NOT NULL,
    created_at timestamptz NOT NULL DEFAULT now(),

    CONSTRAINT users_email_unique UNIQUE (email),
    CONSTRAINT users_email_normalized CHECK (email = lower(email)),
    CONSTRAINT users_email_length CHECK (
        char_length(email) BETWEEN 3 AND 254
    ),
    CONSTRAINT users_password_hash_not_blank CHECK (
        btrim(password_hash) <> ''
    ),
    CONSTRAINT users_display_name_length CHECK (
        char_length(btrim(display_name)) BETWEEN 2 AND 100
    )
);

-- +goose Down
DROP TABLE users;
