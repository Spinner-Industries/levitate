-- +goose Up
-- #3287: a group runs both sides of each exercise in turn (per_exercise), or
-- every left side and then every right side (per_side).
ALTER TABLE workout_supersets
  ADD COLUMN IF NOT EXISTS side_order TEXT NOT NULL DEFAULT 'per_exercise';
ALTER TABLE workout_supersets DROP CONSTRAINT IF EXISTS workout_supersets_side_order_check;
ALTER TABLE workout_supersets ADD CONSTRAINT workout_supersets_side_order_check
  CHECK (side_order IN ('per_exercise', 'per_side'));

-- +goose Down
ALTER TABLE workout_supersets DROP CONSTRAINT IF EXISTS workout_supersets_side_order_check;
ALTER TABLE workout_supersets
  DROP COLUMN IF EXISTS side_order;
