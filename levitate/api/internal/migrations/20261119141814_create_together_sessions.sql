-- +goose Up
-- #2670 (ADR 063): a together session, where two to six people run one
-- workout in App Leads on a shared clock. The host's client sends the flat
-- list of steps; the server owns the position and the phase's end time.
-- A code is unique among the sessions people can still join.
CREATE TABLE IF NOT EXISTS together_sessions (
    id                       UUID        PRIMARY KEY DEFAULT gen_random_uuid(),
    host_user_id             UUID        NOT NULL REFERENCES user_profiles(id) ON DELETE CASCADE,
    code                     TEXT        NOT NULL,
    workout_id               UUID        NOT NULL REFERENCES workouts(id) ON DELETE CASCADE,
    steps                    JSONB       NOT NULL DEFAULT '[]',
    status                   TEXT        NOT NULL DEFAULT 'lobby'
                                         CHECK (status IN ('lobby', 'active', 'finished', 'abandoned')),
    step_index               INT         NOT NULL DEFAULT 0,
    phase                    TEXT        NOT NULL DEFAULT 'work' CHECK (phase IN ('work', 'rest')),
    phase_ends_at            TIMESTAMPTZ,
    phase_total_seconds      INT,
    paused_remaining_seconds INT,
    version                  INT         NOT NULL DEFAULT 1,
    created_at               TIMESTAMPTZ NOT NULL DEFAULT now(),
    started_at               TIMESTAMPTZ,
    ended_at                 TIMESTAMPTZ
);

CREATE UNIQUE INDEX IF NOT EXISTS together_sessions_live_code_idx ON together_sessions (code)
    WHERE status IN ('lobby', 'active');
CREATE INDEX IF NOT EXISTS together_sessions_live_idx ON together_sessions (created_at)
    WHERE status IN ('lobby', 'active');

-- Everyone in a session, the host included. workout_id is the workout this
-- person runs: the host's own, a copy they already held, or a session copy
-- (origin together) made when they joined.
CREATE TABLE IF NOT EXISTS together_participants (
    session_id     UUID        NOT NULL REFERENCES together_sessions(id) ON DELETE CASCADE,
    user_id        UUID        NOT NULL REFERENCES user_profiles(id) ON DELETE CASCADE,
    status         TEXT        NOT NULL DEFAULT 'invited'
                               CHECK (status IN ('invited', 'joined', 'left', 'finished')),
    workout_id     UUID        REFERENCES workouts(id) ON DELETE SET NULL,
    workout_log_id UUID        REFERENCES workout_logs(id) ON DELETE SET NULL,
    joined_at      TIMESTAMPTZ,
    left_at        TIMESTAMPTZ,
    last_seen_at   TIMESTAMPTZ,
    created_at     TIMESTAMPTZ NOT NULL DEFAULT now(),
    PRIMARY KEY (session_id, user_id)
);

CREATE INDEX IF NOT EXISTS together_participants_user_idx ON together_participants (user_id, status);

-- A session copy is a workout like a shared copy: it can be run and logged,
-- never sent on or published.
ALTER TABLE workouts DROP CONSTRAINT IF EXISTS workouts_origin_check;
ALTER TABLE workouts ADD CONSTRAINT workouts_origin_check
    CHECK (origin IN ('user', 'ai', 'marketplace', 'coach', 'shared', 'together'));
ALTER TABLE workouts DROP CONSTRAINT IF EXISTS workouts_together_not_professional;
ALTER TABLE workouts ADD CONSTRAINT workouts_together_not_professional
    CHECK (origin <> 'together' OR workout_type <> 'professional');

-- +goose Down
ALTER TABLE workouts DROP CONSTRAINT IF EXISTS workouts_together_not_professional;
UPDATE workouts SET origin = 'shared' WHERE origin = 'together';
ALTER TABLE workouts DROP CONSTRAINT IF EXISTS workouts_origin_check;
ALTER TABLE workouts ADD CONSTRAINT workouts_origin_check
    CHECK (origin IN ('user', 'ai', 'marketplace', 'coach', 'shared'));
DROP TABLE IF EXISTS together_participants;
DROP TABLE IF EXISTS together_sessions;
