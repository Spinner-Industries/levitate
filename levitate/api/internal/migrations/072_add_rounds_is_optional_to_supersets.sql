-- +goose Up
ALTER TABLE workout_supersets
  ADD COLUMN rounds      INT     NOT NULL DEFAULT 1,
  ADD COLUMN is_optional BOOLEAN NOT NULL DEFAULT false;

-- +goose Down
ALTER TABLE workout_supersets
  DROP COLUMN rounds,
  DROP COLUMN is_optional;
