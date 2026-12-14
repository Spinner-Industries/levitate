-- +goose Up
-- ADR 039: a movement slot is a workout_exercises row naming only a movement;
-- the trainee picks the exercise at workout time.
ALTER TABLE workout_exercises
  ADD COLUMN IF NOT EXISTS slot_kind TEXT NOT NULL DEFAULT 'exercise';
ALTER TABLE workout_exercises
  DROP CONSTRAINT IF EXISTS workout_exercises_slot_kind_check;
ALTER TABLE workout_exercises
  ADD CONSTRAINT workout_exercises_slot_kind_check
  CHECK (slot_kind IN ('exercise', 'movement'));
ALTER TABLE workout_exercises
  ADD COLUMN IF NOT EXISTS default_exercise_id UUID REFERENCES exercises(id) ON DELETE SET NULL;

-- Per-equipment target load for one prescribed set of a movement slot.
CREATE TABLE IF NOT EXISTS workout_exercise_set_loads (
  workout_exercise_set_id UUID NOT NULL REFERENCES workout_exercise_sets(id) ON DELETE CASCADE,
  equipment_type          TEXT NOT NULL,
  target_weight           NUMERIC NOT NULL CHECK (target_weight > 0),
  target_weight_unit      TEXT NOT NULL CHECK (target_weight_unit IN ('lb', 'kg')),
  PRIMARY KEY (workout_exercise_set_id, equipment_type)
);

-- Catalog exercises the author has hidden from a slot's picker.
CREATE TABLE IF NOT EXISTS workout_exercise_exclusions (
  workout_exercise_id UUID NOT NULL REFERENCES workout_exercises(id) ON DELETE CASCADE,
  exercise_id         UUID NOT NULL REFERENCES exercises(id) ON DELETE CASCADE,
  PRIMARY KEY (workout_exercise_id, exercise_id)
);

-- What was actually performed when the set belonged to a movement slot.
ALTER TABLE set_logs
  ADD COLUMN IF NOT EXISTS chosen_exercise_id UUID REFERENCES exercises(id) ON DELETE SET NULL;
ALTER TABLE set_logs
  ADD COLUMN IF NOT EXISTS equipment_type TEXT;

-- +goose Down
ALTER TABLE set_logs DROP COLUMN IF EXISTS equipment_type;
ALTER TABLE set_logs DROP COLUMN IF EXISTS chosen_exercise_id;
DROP TABLE IF EXISTS workout_exercise_exclusions;
DROP TABLE IF EXISTS workout_exercise_set_loads;
ALTER TABLE workout_exercises DROP COLUMN IF EXISTS default_exercise_id;
ALTER TABLE workout_exercises DROP CONSTRAINT IF EXISTS workout_exercises_slot_kind_check;
ALTER TABLE workout_exercises DROP COLUMN IF EXISTS slot_kind;
