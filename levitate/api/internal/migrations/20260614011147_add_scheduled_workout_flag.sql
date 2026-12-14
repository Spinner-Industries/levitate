-- +goose Up
ALTER TABLE scheduled_workouts
    ADD COLUMN IF NOT EXISTS flag_reason TEXT CHECK (flag_reason IN ('wrong_sets_reps','wrong_exercise','missing_info','other')),
    ADD COLUMN IF NOT EXISTS flag_note TEXT;

CREATE INDEX IF NOT EXISTS scheduled_workouts_flag_reason_idx
    ON scheduled_workouts(flag_reason) WHERE flag_reason IS NOT NULL;

-- +goose Down
DROP INDEX IF EXISTS scheduled_workouts_flag_reason_idx;

ALTER TABLE scheduled_workouts
    DROP COLUMN IF EXISTS flag_reason,
    DROP COLUMN IF EXISTS flag_note;
