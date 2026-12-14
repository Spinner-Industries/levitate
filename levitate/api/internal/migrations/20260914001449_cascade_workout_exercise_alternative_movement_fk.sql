-- +goose Up
-- SET NULL is not viable because iOS decodes
-- WorkoutExerciseAlternative.movementId as non-optional.
ALTER TABLE workout_exercise_alternatives
    DROP CONSTRAINT IF EXISTS workout_exercise_alternatives_movement_id_fkey;

ALTER TABLE workout_exercise_alternatives
    ADD CONSTRAINT workout_exercise_alternatives_movement_id_fkey
    FOREIGN KEY (movement_id) REFERENCES movements(id) ON DELETE CASCADE;

-- +goose Down
ALTER TABLE workout_exercise_alternatives
    DROP CONSTRAINT IF EXISTS workout_exercise_alternatives_movement_id_fkey;

ALTER TABLE workout_exercise_alternatives
    ADD CONSTRAINT workout_exercise_alternatives_movement_id_fkey
    FOREIGN KEY (movement_id) REFERENCES movements(id);
