-- +goose Up
ALTER TABLE workout_supersets
  ADD COLUMN IF NOT EXISTS setup_sec INT NOT NULL DEFAULT 0;

-- +goose Down
ALTER TABLE workout_supersets
  DROP COLUMN IF EXISTS setup_sec;
