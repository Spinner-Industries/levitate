-- +goose Up
-- An alternative may name the exercise it is, so a switch to it brings that
-- exercise's equipment, sides, form cues, video and pose. Deleting the
-- exercise keeps the alternative, unlinked.
ALTER TABLE workout_exercise_alternatives
  ADD COLUMN IF NOT EXISTS exercise_id UUID REFERENCES exercises(id) ON DELETE SET NULL;

-- Barbell and dumbbell versions share a movement, so the movement no longer
-- identifies an alternative: each row gets its own id.
ALTER TABLE workout_exercise_alternatives
  ADD COLUMN IF NOT EXISTS id UUID NOT NULL DEFAULT gen_random_uuid();
ALTER TABLE workout_exercise_alternatives
  DROP CONSTRAINT IF EXISTS workout_exercise_alternatives_pkey;
ALTER TABLE workout_exercise_alternatives
  ADD CONSTRAINT workout_exercise_alternatives_pkey PRIMARY KEY (id);

-- An exercise lists a linked exercise once. Unlinked rows carry no unique
-- key, so a deleted exercise's SET NULL can never collide with one.
CREATE UNIQUE INDEX IF NOT EXISTS workout_exercise_alternatives_exercise_key
    ON workout_exercise_alternatives (workout_exercise_id, exercise_id)
    WHERE exercise_id IS NOT NULL;

-- +goose Down
DROP INDEX IF EXISTS workout_exercise_alternatives_exercise_key;
DELETE FROM workout_exercise_alternatives a
 USING workout_exercise_alternatives b
 WHERE a.workout_exercise_id = b.workout_exercise_id
   AND a.movement_id = b.movement_id
   AND (a.sort_order, a.id) > (b.sort_order, b.id);
ALTER TABLE workout_exercise_alternatives
  DROP CONSTRAINT IF EXISTS workout_exercise_alternatives_pkey;
ALTER TABLE workout_exercise_alternatives
  ADD CONSTRAINT workout_exercise_alternatives_pkey PRIMARY KEY (workout_exercise_id, movement_id);
ALTER TABLE workout_exercise_alternatives DROP COLUMN IF EXISTS id;
ALTER TABLE workout_exercise_alternatives DROP COLUMN IF EXISTS exercise_id;
