-- Numbered 079 (not 078): production already recorded versions 77 and 78 for
-- the weekly-queue tables (a duplicate migration that shipped and was reconciled
-- in-place during an incident). This must be a version prod has NOT applied so
-- it actually runs there and creates queued_workouts, which was previously
-- shadowed behind an already-applied version. CREATE ... IF NOT EXISTS keeps it
-- safe on fresh databases too.

-- +goose Up

CREATE TABLE IF NOT EXISTS queued_workouts (
    id               UUID        PRIMARY KEY DEFAULT gen_random_uuid(),
    user_id          UUID        NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    workout_id       UUID        REFERENCES workouts(id) ON DELETE SET NULL,
    workout_name     TEXT        NOT NULL DEFAULT '',
    repeat_weekly    BOOLEAN     NOT NULL DEFAULT false,
    times_per_week   INT         NOT NULL DEFAULT 1,
    week_start       DATE        NOT NULL,
    sort_order       INT         NOT NULL DEFAULT 0,
    notes            TEXT,
    repeated_from_id UUID        REFERENCES queued_workouts(id) ON DELETE SET NULL,
    created_at       TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE INDEX queued_workouts_user_week_idx ON queued_workouts (user_id, week_start DESC);

-- Idempotent recurrence: each source row generates at most one child row.
CREATE UNIQUE INDEX queued_workouts_regen_idempotent
    ON queued_workouts(repeated_from_id) WHERE repeated_from_id IS NOT NULL;

-- Migrate existing weekly goals that have a workout_id into queued_workouts.
-- week_start is set to the most recent Sunday (Sunday-anchored week).
-- Goals without a workout_id (minute/checkbox goals with no workout) are
-- retired via archived_at below — they do not map to the queue concept.
INSERT INTO queued_workouts (user_id, workout_id, workout_name, repeat_weekly, times_per_week, week_start, sort_order, created_at)
SELECT
    g.user_id,
    g.workout_id,
    COALESCE(
        (SELECT name FROM workouts WHERE id = g.workout_id ORDER BY version DESC LIMIT 1),
        g.name
    ),
    true,
    1,
    (now()::date - CAST(EXTRACT(DOW FROM now()) AS INTEGER))::date,
    g.sort_order,
    g.created_at
FROM weekly_goals g
WHERE g.workout_id IS NOT NULL
  AND g.archived_at IS NULL;

-- Archive goals that had no associated workout — they cannot be expressed as
-- queued_workouts entries.
UPDATE weekly_goals
SET archived_at = now()
WHERE workout_id IS NULL AND archived_at IS NULL;

-- +goose Down

DROP INDEX IF EXISTS queued_workouts_regen_idempotent;
DROP INDEX IF EXISTS queued_workouts_user_week_idx;
DROP TABLE IF EXISTS queued_workouts;

UPDATE weekly_goals SET archived_at = NULL WHERE archived_at IS NOT NULL;
