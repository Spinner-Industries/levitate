-- +goose Up
-- Re-apply in case the column was never actually created (38 may have been a no-op due to prior state)
ALTER TABLE workout_logs
    ADD COLUMN IF NOT EXISTS scheduled_workout_id UUID REFERENCES scheduled_workouts(id) ON DELETE SET NULL;

CREATE INDEX IF NOT EXISTS workout_logs_scheduled_workout_id_idx ON workout_logs(scheduled_workout_id);

-- +goose Down
DROP INDEX IF EXISTS workout_logs_scheduled_workout_id_idx;
ALTER TABLE workout_logs DROP COLUMN IF EXISTS scheduled_workout_id;
