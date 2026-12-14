-- +goose Up
-- #2671 (ADR 063): the shared clock. A set event is one person logging (or
-- skipping) one step; the rest starts once everyone seen lately has one for
-- the step. Logging a step again replaces the event. paused_at marks a
-- paused session, whose remaining time is in paused_remaining_seconds for a
-- phase that has an end.
ALTER TABLE together_sessions ADD COLUMN IF NOT EXISTS paused_at TIMESTAMPTZ;

CREATE TABLE IF NOT EXISTS together_set_events (
    id            UUID        PRIMARY KEY DEFAULT gen_random_uuid(),
    session_id    UUID        NOT NULL REFERENCES together_sessions(id) ON DELETE CASCADE,
    user_id       UUID        NOT NULL REFERENCES user_profiles(id) ON DELETE CASCADE,
    step_index    INT         NOT NULL CHECK (step_index >= 0),
    exercise_name TEXT,
    weight        NUMERIC,
    weight_unit   TEXT        CHECK (weight_unit IN ('lb', 'kg')),
    reps          INT,
    is_pr         BOOLEAN     NOT NULL DEFAULT false,
    skipped       BOOLEAN     NOT NULL DEFAULT false,
    created_at    TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE UNIQUE INDEX IF NOT EXISTS together_set_events_step_idx ON together_set_events (session_id, step_index, user_id);
CREATE INDEX IF NOT EXISTS together_set_events_recent_idx ON together_set_events (session_id, created_at DESC);

-- A fist bump on a set event, one per person per set.
CREATE TABLE IF NOT EXISTS together_set_bumps (
    set_event_id UUID        NOT NULL REFERENCES together_set_events(id) ON DELETE CASCADE,
    user_id      UUID        NOT NULL REFERENCES user_profiles(id) ON DELETE CASCADE,
    created_at   TIMESTAMPTZ NOT NULL DEFAULT now(),
    PRIMARY KEY (set_event_id, user_id)
);

-- +goose Down
DROP TABLE IF EXISTS together_set_bumps;
DROP TABLE IF EXISTS together_set_events;
ALTER TABLE together_sessions DROP COLUMN IF EXISTS paused_at;
