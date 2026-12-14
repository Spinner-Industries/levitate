-- +goose Up
-- ADR 031 Task 17: deloads the engine offered. One row per offer: which signal
-- fired and the sentence shown to the user, the seven days it covers, and the
-- user's answer (NULL until accepted or dismissed). starts_at also spaces
-- offers: none is made within 42 days of the previous one's start, whatever
-- its disposition.
CREATE TABLE IF NOT EXISTS deloads (
    id                UUID        PRIMARY KEY DEFAULT gen_random_uuid(),
    user_id           UUID        NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    signal            TEXT        NOT NULL CHECK (signal IN ('load_spike', 'target_misses', 'form_breakdown')),
    reason            TEXT        NOT NULL,
    reduction_percent SMALLINT    NOT NULL CHECK (reduction_percent BETWEEN 0 AND 100),
    starts_at         TIMESTAMPTZ NOT NULL,
    ends_at           TIMESTAMPTZ NOT NULL,
    disposition       TEXT        CHECK (disposition IN ('accepted', 'dismissed')),
    decided_at        TIMESTAMPTZ,
    created_at        TIMESTAMPTZ NOT NULL DEFAULT now(),
    CHECK (ends_at > starts_at),
    CHECK ((disposition IS NULL) = (decided_at IS NULL))
);

CREATE INDEX IF NOT EXISTS deloads_user_starts_idx ON deloads (user_id, starts_at DESC);

-- The adaptive workout versions an accepted deload cut, so the cut sets can be
-- put back once it ends. workout_id is the version before the cut.
CREATE TABLE IF NOT EXISTS deload_workouts (
    deload_id   UUID        NOT NULL REFERENCES deloads(id) ON DELETE CASCADE,
    workout_id  UUID        NOT NULL REFERENCES workouts(id) ON DELETE CASCADE,
    restored_at TIMESTAMPTZ,
    PRIMARY KEY (deload_id, workout_id)
);

-- +goose Down
DROP TABLE IF EXISTS deload_workouts;
DROP TABLE IF EXISTS deloads;
