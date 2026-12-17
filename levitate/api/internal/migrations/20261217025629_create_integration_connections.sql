-- +goose Up
-- A user's link to another service (Strava, Google Calendar), one per user and
-- provider. The tokens are AES-GCM encrypted with INTEGRATION_TOKEN_KEY, as
-- apple_credentials' refresh tokens are with theirs.
CREATE TABLE IF NOT EXISTS integration_connections (
    id                      UUID        PRIMARY KEY DEFAULT gen_random_uuid(),
    user_id                 UUID        NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    provider                TEXT        NOT NULL CHECK (provider IN ('strava', 'google_calendar')),
    external_account_id     TEXT        NOT NULL,
    external_account_name   TEXT,
    scopes                  TEXT[]      NOT NULL DEFAULT '{}',
    access_token_encrypted  BYTEA       NOT NULL,
    refresh_token_encrypted BYTEA,
    expires_at              TIMESTAMPTZ,
    status                  TEXT        NOT NULL DEFAULT 'connected' CHECK (status IN ('connected', 'needs_reconnect')),
    last_sync_at            TIMESTAMPTZ,
    last_error              TEXT,
    settings                JSONB       NOT NULL DEFAULT '{}',
    created_at              TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at              TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE UNIQUE INDEX IF NOT EXISTS integration_connections_user_provider
    ON integration_connections (user_id, provider);

-- OAuth states already used, so each is accepted once. A row outlives its
-- state's ten minutes only until the next consume prunes it.
CREATE TABLE IF NOT EXISTS integration_oauth_states (
    nonce      TEXT        PRIMARY KEY,
    user_id    UUID        NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    expires_at TIMESTAMPTZ NOT NULL
);

-- +goose Down
DROP TABLE IF EXISTS integration_oauth_states;
DROP TABLE IF EXISTS integration_connections;
