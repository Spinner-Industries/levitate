-- +goose Up
-- What reading changes back from a connection's Levitate calendar keeps:
-- the calendar's sync token for incremental reads, the push channel Google
-- notifies (its id, a hash of the token it echoes, Google's resource id and
-- when it expires), and when anything last changed on either side, which
-- sets how often the connection is synced without a notification.
CREATE TABLE IF NOT EXISTS google_calendar_watches (
    connection_id       UUID        PRIMARY KEY REFERENCES integration_connections(id) ON DELETE CASCADE,
    calendar_id         TEXT        NOT NULL,
    sync_token          TEXT,
    channel_id          TEXT        UNIQUE,
    channel_token_hash  TEXT,
    channel_resource_id TEXT,
    channel_expires_at  TIMESTAMPTZ,
    last_change_at      TIMESTAMPTZ,
    updated_at          TIMESTAMPTZ NOT NULL DEFAULT now()
);

-- +goose Down
DROP TABLE IF EXISTS google_calendar_watches;
