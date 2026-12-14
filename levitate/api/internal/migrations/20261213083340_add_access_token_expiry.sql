-- +goose Up
-- Personal access tokens may expire (#3389). Tokens made before this have no
-- expiry; new ones default to a year in the application.
ALTER TABLE personal_access_tokens ADD COLUMN IF NOT EXISTS expires_at TIMESTAMPTZ;

-- +goose Down
ALTER TABLE personal_access_tokens DROP COLUMN IF EXISTS expires_at;
