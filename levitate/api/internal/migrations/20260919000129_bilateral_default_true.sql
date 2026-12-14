-- +goose Up
ALTER TABLE exercises ALTER COLUMN is_bilateral SET DEFAULT true;
ALTER TABLE workout_exercises ALTER COLUMN is_bilateral SET DEFAULT true;

-- +goose Down
ALTER TABLE exercises ALTER COLUMN is_bilateral SET DEFAULT false;
ALTER TABLE workout_exercises ALTER COLUMN is_bilateral SET DEFAULT false;
