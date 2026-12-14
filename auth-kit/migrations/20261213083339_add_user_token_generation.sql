-- +goose Up
-- Session revocation (#3389): every app-issued JWT carries the generation its
-- user had when it was signed, and the middleware rejects one that no longer
-- matches. Bumping it signs the user out everywhere.
ALTER TABLE users ADD COLUMN IF NOT EXISTS token_generation BIGINT NOT NULL DEFAULT 0;

-- +goose Down
ALTER TABLE users DROP COLUMN IF EXISTS token_generation;
