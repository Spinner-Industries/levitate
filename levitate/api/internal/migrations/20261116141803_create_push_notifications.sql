-- +goose Up
-- #2570 (ADR 060): push notifications. A device token belongs to the user who
-- last registered it, so signing in as someone else on the same phone moves
-- it. environment says which APNs host the token is good for: 'sandbox' for a
-- development build, 'production' for TestFlight and the App Store.
CREATE TABLE IF NOT EXISTS device_tokens (
    token       TEXT        PRIMARY KEY,
    user_id     UUID        NOT NULL REFERENCES user_profiles(id) ON DELETE CASCADE,
    environment TEXT        NOT NULL DEFAULT 'production' CHECK (environment IN ('production', 'sandbox')),
    created_at  TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at  TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE INDEX IF NOT EXISTS device_tokens_user_idx ON device_tokens (user_id);

-- The outbox: a row per notification, written in the same transaction as the
-- event (a follow, fist bump, comment, share or coach message) and deleted by
-- the API's push worker once delivered or given up on. The text is rendered
-- at send time from kind, the actor and data.
CREATE TABLE IF NOT EXISTS notification_outbox (
    id              UUID        PRIMARY KEY DEFAULT gen_random_uuid(),
    user_id         UUID        NOT NULL REFERENCES user_profiles(id) ON DELETE CASCADE,
    actor_id        UUID        NOT NULL REFERENCES user_profiles(id) ON DELETE CASCADE,
    kind            TEXT        NOT NULL,
    data            JSONB       NOT NULL DEFAULT '{}',
    attempts        INT         NOT NULL DEFAULT 0,
    next_attempt_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    last_error      TEXT,
    created_at      TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE INDEX IF NOT EXISTS notification_outbox_due_idx ON notification_outbox (next_attempt_at);

-- Which kinds of push a user wants, by group (follows, fist_bumps, comments,
-- shares, coach_messages). A group missing from the object is on.
ALTER TABLE user_profiles ADD COLUMN IF NOT EXISTS notification_prefs JSONB NOT NULL DEFAULT '{}';

-- +goose Down
ALTER TABLE user_profiles DROP COLUMN IF EXISTS notification_prefs;
DROP TABLE IF EXISTS notification_outbox;
DROP TABLE IF EXISTS device_tokens;
