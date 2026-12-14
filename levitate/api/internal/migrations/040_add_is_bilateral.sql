-- +goose Up
ALTER TABLE exercises
    ADD COLUMN IF NOT EXISTS is_bilateral BOOLEAN NOT NULL DEFAULT false;

ALTER TABLE workout_exercises
    ADD COLUMN IF NOT EXISTS is_bilateral BOOLEAN NOT NULL DEFAULT false;

-- +goose Down
ALTER TABLE exercises
    DROP COLUMN is_bilateral;

ALTER TABLE workout_exercises
    DROP COLUMN is_bilateral;
