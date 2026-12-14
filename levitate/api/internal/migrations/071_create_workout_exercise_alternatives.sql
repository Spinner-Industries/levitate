-- +goose Up
CREATE TABLE workout_exercise_alternatives (
  workout_exercise_id  UUID NOT NULL REFERENCES workout_exercises(id) ON DELETE CASCADE,
  movement_id          UUID NOT NULL REFERENCES movements(id),
  movement_name        TEXT NOT NULL,
  sort_order           INT  NOT NULL DEFAULT 0,
  notes                TEXT,
  PRIMARY KEY (workout_exercise_id, movement_id)
);

CREATE INDEX workout_exercise_alternatives_exercise_order_idx
    ON workout_exercise_alternatives (workout_exercise_id, sort_order);

-- +goose Down
DROP TABLE workout_exercise_alternatives;
