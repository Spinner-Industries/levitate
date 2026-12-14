-- +goose Up
-- Personal access tokens (ADR 070): a credential a non-interactive client,
-- such as the data MCP server, holds in place of the 30-day Sign in with Apple
-- JWT. Only the SHA-256 of a token is stored (hex); the token itself is shown
-- once, when it is made, and never again. Rows go with the user's account.
CREATE TABLE IF NOT EXISTS personal_access_tokens (
    id           UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    user_id      UUID NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    name         TEXT NOT NULL,
    token_hash   TEXT NOT NULL UNIQUE,
    created_at   TIMESTAMPTZ NOT NULL DEFAULT now(),
    last_used_at TIMESTAMPTZ,
    revoked_at   TIMESTAMPTZ
);

CREATE INDEX IF NOT EXISTS personal_access_tokens_user_idx ON personal_access_tokens (user_id);

-- +goose Down
DROP TABLE IF EXISTS personal_access_tokens;
