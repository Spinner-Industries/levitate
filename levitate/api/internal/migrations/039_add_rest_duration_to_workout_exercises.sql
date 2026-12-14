-- +goose Up
ALTER TABLE workout_exercises
    ADD COLUMN IF NOT EXISTS rest_duration INT;

-- +goose Down
ALTER TABLE workout_exercises
    DROP COLUMN rest_duration;
