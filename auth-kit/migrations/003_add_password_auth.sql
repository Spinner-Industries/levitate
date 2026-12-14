-- +goose Up
-- Allow email-only accounts (no Apple ID).
ALTER TABLE users ALTER COLUMN apple_id DROP NOT NULL;
-- Store bcrypt-hashed password for email/password auth.
ALTER TABLE users ADD COLUMN password_hash TEXT;
-- Email must be unique among email-password users (apple_id IS NULL).
CREATE UNIQUE INDEX users_email_password_unique ON users (email) WHERE apple_id IS NULL AND email != '';

-- +goose Down
DROP INDEX users_email_password_unique;
ALTER TABLE users DROP COLUMN password_hash;
ALTER TABLE users ALTER COLUMN apple_id SET NOT NULL;
