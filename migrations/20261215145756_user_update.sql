-- +goose Up
ALTER TABLE users
	ADD COLUMN username text,
	ADD CONSTRAINT users_username_format
		CHECK (username ~ '^[a-z0-9_]{3,32}$'),
	ADD CONSTRAINT users_username_unique UNIQUE (username);

-- +goose Down
ALTER TABLE users
	DROP COLUMN username;