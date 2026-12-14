-- +goose Up
CREATE TABLE workout_logs (
    id               UUID        PRIMARY KEY DEFAULT gen_random_uuid(),
    workout_id       UUID        NOT NULL REFERENCES workouts(id) ON DELETE CASCADE,
    created_by       UUID        REFERENCES users(id) ON DELETE SET NULL,
    date             TIMESTAMPTZ NOT NULL DEFAULT now(),
    duration_seconds INT         NOT NULL DEFAULT 0,
    session_mode     TEXT        NOT NULL DEFAULT 'youLead'
                                 CHECK (session_mode IN ('youLead','appLeads')),
    notes            TEXT,
    created_at       TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE TABLE set_logs (
    id              UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    workout_log_id  UUID NOT NULL REFERENCES workout_logs(id) ON DELETE CASCADE,
    exercise_id     UUID REFERENCES workout_exercises(id) ON DELETE SET NULL,
    movement_name   TEXT NOT NULL DEFAULT '',
    set_number      INT  NOT NULL,
    weight          DOUBLE PRECISION,
    weight_unit     TEXT DEFAULT 'lb',
    reps            INT,
    duration_seconds INT,
    distance        DOUBLE PRECISION,
    distance_unit   TEXT,
    created_at      TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE INDEX workout_logs_workout_id_idx ON workout_logs(workout_id);
CREATE INDEX workout_logs_created_by_idx ON workout_logs(created_by);
CREATE INDEX set_logs_workout_log_id_idx ON set_logs(workout_log_id);

-- +goose Down
DROP TABLE set_logs;
DROP TABLE workout_logs;
