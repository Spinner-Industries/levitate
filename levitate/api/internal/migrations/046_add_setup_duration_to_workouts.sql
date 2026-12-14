-- +goose Up
ALTER TABLE workouts ADD COLUMN IF NOT EXISTS setup_duration INT NOT NULL DEFAULT 0;

-- +goose Down
ALTER TABLE workouts DROP COLUMN IF EXISTS setup_duration;
