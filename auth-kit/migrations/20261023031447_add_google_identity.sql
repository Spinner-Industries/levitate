-- +goose Up
-- Google sign-in: a user's Google subject, and the refresh tokens Google issued
-- per client, mirroring apple_id and apple_credentials.
ALTER TABLE users ADD COLUMN IF NOT EXISTS google_id TEXT;
CREATE UNIQUE INDEX IF NOT EXISTS users_google_id_unique ON users (google_id) WHERE google_id IS NOT NULL;

CREATE TABLE IF NOT EXISTS google_credentials (
    user_id                 UUID        NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    client_id               TEXT        NOT NULL,
    encrypted_refresh_token BYTEA       NOT NULL,
    updated_at              TIMESTAMPTZ NOT NULL DEFAULT now(),
    PRIMARY KEY (user_id, client_id)
);

-- Email is unique among email-password users only, so a Google user may share
-- an email with one. Every existing row has google_id NULL, so the new index
-- covers exactly the rows the old one did. It is created before the old one is
-- dropped, so password emails are never left unguarded.
CREATE UNIQUE INDEX IF NOT EXISTS users_email_password_unique_v2 ON users (email) WHERE apple_id IS NULL AND google_id IS NULL AND email != '';
DROP INDEX IF EXISTS users_email_password_unique;

-- +goose Down
-- users_email_password_unique covers Google-only users too, so one sharing an
-- email with a password user or another Google user would fail it. Without
-- google_id those rows can no longer sign in anyway; clearing their email takes
-- them out of the index (and of password sign-in) while keeping each row, and
-- the app data hanging off its id.
UPDATE users SET email = '' WHERE apple_id IS NULL AND google_id IS NOT NULL;
CREATE UNIQUE INDEX IF NOT EXISTS users_email_password_unique ON users (email) WHERE apple_id IS NULL AND email != '';
DROP INDEX IF EXISTS users_email_password_unique_v2;
DROP TABLE IF EXISTS google_credentials;
DROP INDEX IF EXISTS users_google_id_unique;
ALTER TABLE users DROP COLUMN IF EXISTS google_id;
