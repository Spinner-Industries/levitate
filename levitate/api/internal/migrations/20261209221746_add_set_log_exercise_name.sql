-- +goose Up
-- #3359: an exercise added mid-session and not kept has no workout_exercises
-- row, so its set names the exercise picked ("Bulgarian Split Squat") itself.
-- movement_name stays the history identity.
ALTER TABLE set_logs ADD COLUMN IF NOT EXISTS exercise_name TEXT;

-- +goose Down
ALTER TABLE set_logs DROP COLUMN IF EXISTS exercise_name;
