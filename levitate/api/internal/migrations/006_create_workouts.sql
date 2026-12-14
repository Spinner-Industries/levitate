-- +goose Up
CREATE TABLE workouts (
    id                   UUID        PRIMARY KEY DEFAULT gen_random_uuid(),
    name                 TEXT        NOT NULL,
    workout_type         TEXT        NOT NULL DEFAULT 'personalized'
                                     CHECK (workout_type IN ('personalized','professional')),
    default_session_mode TEXT        NOT NULL DEFAULT 'youLead'
                                     CHECK (default_session_mode IN ('youLead','appLeads')),
    default_rest_duration INT        NOT NULL DEFAULT 60,
    notes                TEXT,
    created_by           UUID        REFERENCES users(id) ON DELETE SET NULL,
    created_at           TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at           TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE TABLE workout_exercises (
    id                 UUID        PRIMARY KEY DEFAULT gen_random_uuid(),
    workout_id         UUID        NOT NULL REFERENCES workouts(id) ON DELETE CASCADE,
    movement_id        UUID        REFERENCES movements(id) ON DELETE SET NULL,
    movement_name      TEXT        NOT NULL DEFAULT '',
    exercise_type      TEXT        NOT NULL DEFAULT 'set'
                                   CHECK (exercise_type IN ('set','timer','distance')),
    section            TEXT        NOT NULL DEFAULT 'main'
                                   CHECK (section IN ('warmup','main','cooldown')),
    sort_order         INT         NOT NULL DEFAULT 0,
    -- Set & reps fields
    suggested_sets     INT,
    suggested_reps     INT,
    resistance_type    TEXT,
    weight_type        TEXT,
    -- Timer fields
    suggested_duration INT,        -- seconds
    -- Distance fields
    suggested_distance DOUBLE PRECISION,
    distance_unit      TEXT,
    -- Common
    notes              TEXT,
    created_at         TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at         TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE INDEX workout_exercises_workout_id_idx ON workout_exercises(workout_id);
CREATE INDEX workouts_created_by_idx ON workouts(created_by);

-- +goose Down
DROP TABLE workout_exercises;
DROP TABLE workouts;
