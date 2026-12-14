-- +goose Up
ALTER TABLE workout_exercises
    ADD COLUMN IF NOT EXISTS inter_side_rest_sec INT;

-- +goose Down
ALTER TABLE workout_exercises
    DROP COLUMN IF EXISTS inter_side_rest_sec;
