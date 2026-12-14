-- +goose Up
-- ADR 031 Task 19: substitution suggestions made after repeated pain reports
-- on one movement. Only ever a suggestion: nothing here changes a workout.
-- movement_key matches the movement as the engine does (movement id, else
-- name). An open suggestion has dismissed_at NULL, and at most one is open per
-- movement; a dismissal suppresses new ones for that movement for 30 days.
CREATE TABLE IF NOT EXISTS pain_substitution_suggestions (
    id                     UUID        PRIMARY KEY DEFAULT gen_random_uuid(),
    user_id                UUID        NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    movement_key           TEXT        NOT NULL,
    exercise_name          TEXT        NOT NULL,
    substitute_movement_id UUID        REFERENCES movements(id) ON DELETE SET NULL,
    substitute_name        TEXT,
    message                TEXT        NOT NULL,
    created_at             TIMESTAMPTZ NOT NULL DEFAULT now(),
    dismissed_at           TIMESTAMPTZ
);

CREATE UNIQUE INDEX IF NOT EXISTS pain_substitution_suggestions_one_open
    ON pain_substitution_suggestions (user_id, movement_key) WHERE dismissed_at IS NULL;

CREATE INDEX IF NOT EXISTS pain_substitution_suggestions_user_movement_idx
    ON pain_substitution_suggestions (user_id, movement_key, dismissed_at DESC);

-- +goose Down
DROP TABLE IF EXISTS pain_substitution_suggestions;
