-- +goose Up
CREATE TABLE workout_exercise_sets (
  id                   UUID PRIMARY KEY DEFAULT gen_random_uuid(),
  workout_exercise_id  UUID NOT NULL REFERENCES workout_exercises(id) ON DELETE CASCADE,
  set_index            INT  NOT NULL,
  set_type             TEXT NOT NULL DEFAULT 'working',
  reps_lo              INT,
  reps_hi              INT,
  duration_sec         INT,
  tempo                TEXT,
  target_rpe_lo        INT,
  target_rpe_hi        INT,
  weight_hint          TEXT,
  rest_after_sec       INT,
  notes                TEXT,
  created_at           TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE UNIQUE INDEX workout_exercise_sets_exercise_set_idx
    ON workout_exercise_sets (workout_exercise_id, set_index);

-- +goose Down
DROP TABLE workout_exercise_sets;
