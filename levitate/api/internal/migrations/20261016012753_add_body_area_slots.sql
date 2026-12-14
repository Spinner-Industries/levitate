-- +goose Up
-- ADR 041: a body-area slot names one or more muscle groups; the trainee picks
-- any exercise whose movement trains one of them as a primary muscle.
ALTER TABLE workout_exercises ADD COLUMN IF NOT EXISTS muscle_groups TEXT[];
ALTER TABLE workout_exercises DROP CONSTRAINT IF EXISTS workout_exercises_slot_kind_check;
ALTER TABLE workout_exercises ADD CONSTRAINT workout_exercises_slot_kind_check
  CHECK (slot_kind IN ('exercise', 'movement', 'family', 'body_area'));

-- +goose Down
UPDATE workout_exercises SET slot_kind = 'exercise' WHERE slot_kind = 'body_area';
ALTER TABLE workout_exercises DROP CONSTRAINT IF EXISTS workout_exercises_slot_kind_check;
ALTER TABLE workout_exercises ADD CONSTRAINT workout_exercises_slot_kind_check
  CHECK (slot_kind IN ('exercise', 'movement', 'family'));
ALTER TABLE workout_exercises DROP COLUMN IF EXISTS muscle_groups;
