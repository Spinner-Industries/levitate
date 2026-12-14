-- +goose Up
ALTER TABLE workout_exercises ADD COLUMN exercise_name TEXT NOT NULL DEFAULT '';

-- +goose Down
ALTER TABLE workout_exercises DROP COLUMN exercise_name;
