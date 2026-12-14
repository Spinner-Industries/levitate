-- +goose Up
-- ADR 031 Task 18: each time the engine added working sets to a muscle
-- group's primary movement on a stalled trend. The latest row per muscle group
-- spaces escalations a week apart; weekly_sets_before/after record the dose
-- change the reason reported.
CREATE TABLE IF NOT EXISTS volume_escalations (
    id                 UUID        PRIMARY KEY DEFAULT gen_random_uuid(),
    user_id            UUID        NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    muscle_group       TEXT        NOT NULL,
    workout_id         UUID        NOT NULL REFERENCES workouts(id) ON DELETE CASCADE,
    exercise_name      TEXT        NOT NULL,
    weekly_sets_before INTEGER     NOT NULL,
    weekly_sets_after  INTEGER     NOT NULL CHECK (weekly_sets_after > weekly_sets_before),
    reason             TEXT        NOT NULL,
    created_at         TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE INDEX IF NOT EXISTS volume_escalations_user_group_idx
    ON volume_escalations (user_id, muscle_group, created_at DESC);

-- +goose Down
DROP TABLE IF EXISTS volume_escalations;
