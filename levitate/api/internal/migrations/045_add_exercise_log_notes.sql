-- +goose Up
-- Per-exercise session notes: lets users record pain, feedback, or anything
-- specific to that exercise during a workout session.
CREATE TABLE exercise_log_notes (
    id              UUID        PRIMARY KEY DEFAULT gen_random_uuid(),
    workout_log_id  UUID        NOT NULL REFERENCES workout_logs(id) ON DELETE CASCADE,
    exercise_id     UUID        REFERENCES workout_exercises(id),   -- nullable: exercises added mid-session have no FK
    movement_name   TEXT        NOT NULL DEFAULT '',
    notes           TEXT        NOT NULL,
    created_at      TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE INDEX ON exercise_log_notes(workout_log_id);

-- +goose Down
DROP TABLE exercise_log_notes;
