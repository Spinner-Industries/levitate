-- +goose Up
CREATE TYPE user_type AS ENUM ('free', 'basic', 'pro', 'admin');

CREATE TABLE user_profiles (
    id         UUID PRIMARY KEY REFERENCES users(id) ON DELETE CASCADE,
    name       TEXT NOT NULL DEFAULT '',
    email      TEXT NOT NULL DEFAULT '',
    user_type  user_type NOT NULL DEFAULT 'pro',  -- beta: all users start as pro
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now()
);

-- +goose Down
DROP TABLE user_profiles;
DROP TYPE user_type;
