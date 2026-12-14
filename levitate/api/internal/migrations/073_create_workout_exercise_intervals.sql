-- +goose Up
ALTER TABLE workout_exercises
  DROP CONSTRAINT workout_exercises_exercise_type_check;

ALTER TABLE workout_exercises
  ADD CONSTRAINT workout_exercises_exercise_type_check
  CHECK (exercise_type IN ('set','timer','distance','interval'));

CREATE TABLE workout_exercise_intervals (
    id                  UUID        PRIMARY KEY DEFAULT gen_random_uuid(),
    workout_exercise_id UUID        NOT NULL REFERENCES workout_exercises(id) ON DELETE CASCADE,
    work_duration_sec   INT         NOT NULL,
    rest_duration_sec   INT         NOT NULL,
    rounds              INT         NOT NULL DEFAULT 1,
    notes               TEXT,
    created_at          TIMESTAMPTZ NOT NULL DEFAULT now(),
    UNIQUE (workout_exercise_id)
);

-- +goose Down
DROP TABLE workout_exercise_intervals;

ALTER TABLE workout_exercises
  DROP CONSTRAINT workout_exercises_exercise_type_check;

ALTER TABLE workout_exercises
  ADD CONSTRAINT workout_exercises_exercise_type_check
  CHECK (exercise_type IN ('set','timer','distance'));
