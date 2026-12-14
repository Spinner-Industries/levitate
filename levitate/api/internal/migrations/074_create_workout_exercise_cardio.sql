-- +goose Up
ALTER TABLE workout_exercises
  DROP CONSTRAINT workout_exercises_exercise_type_check;

ALTER TABLE workout_exercises
  ADD CONSTRAINT workout_exercises_exercise_type_check
  CHECK (exercise_type IN ('set','timer','distance','interval','cardio'));

CREATE TABLE workout_exercise_cardio (
    id                  UUID        PRIMARY KEY DEFAULT gen_random_uuid(),
    workout_exercise_id UUID        NOT NULL REFERENCES workout_exercises(id) ON DELETE CASCADE,
    modality            TEXT        NOT NULL DEFAULT 'any',
    notes               TEXT,
    created_at          TIMESTAMPTZ NOT NULL DEFAULT now(),
    UNIQUE (workout_exercise_id)
);

-- +goose Down
DROP TABLE workout_exercise_cardio;

ALTER TABLE workout_exercises
  DROP CONSTRAINT workout_exercises_exercise_type_check;

ALTER TABLE workout_exercises
  ADD CONSTRAINT workout_exercises_exercise_type_check
  CHECK (exercise_type IN ('set','timer','distance','interval'));
