-- +goose Up
ALTER TABLE workout_supersets
  ADD COLUMN rest_between_exercises_sec INT NOT NULL DEFAULT 0,
  ADD COLUMN rest_after_round_sec INT NOT NULL DEFAULT 0;

-- +goose Down
ALTER TABLE workout_supersets
  DROP COLUMN rest_between_exercises_sec,
  DROP COLUMN rest_after_round_sec;
