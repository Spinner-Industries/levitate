-- +goose Up
-- exercise_pain_logs.exercise_id previously referenced exercises(id) (the catalog),
-- but workout sessions only have workout_exercises.id available. Change the FK so that
-- pain logged during a session can link to the specific workout exercise instance.
-- Made nullable (SET NULL) so deleting a workout exercise doesn't cascade-delete pain history.
ALTER TABLE exercise_pain_logs
    DROP CONSTRAINT exercise_pain_logs_exercise_id_fkey;

ALTER TABLE exercise_pain_logs
    ALTER COLUMN exercise_id DROP NOT NULL;

ALTER TABLE exercise_pain_logs
    ADD CONSTRAINT exercise_pain_logs_exercise_id_fkey
    FOREIGN KEY (exercise_id) REFERENCES workout_exercises(id) ON DELETE SET NULL;

-- +goose Down
ALTER TABLE exercise_pain_logs
    DROP CONSTRAINT exercise_pain_logs_exercise_id_fkey;

ALTER TABLE exercise_pain_logs
    ALTER COLUMN exercise_id SET NOT NULL;

ALTER TABLE exercise_pain_logs
    ADD CONSTRAINT exercise_pain_logs_exercise_id_fkey
    FOREIGN KEY (exercise_id) REFERENCES exercises(id) ON DELETE CASCADE;
