-- +goose Up
CREATE TABLE exercises (
    id                 UUID        PRIMARY KEY DEFAULT gen_random_uuid(),
    name               TEXT        NOT NULL,
    movement_id        UUID        REFERENCES movements(id) ON DELETE SET NULL,
    movement_name      TEXT        NOT NULL DEFAULT '',
    exercise_type      TEXT        NOT NULL DEFAULT 'set'
                                   CHECK (exercise_type IN ('set', 'timer', 'distance')),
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
    section            TEXT        NOT NULL DEFAULT 'main'
                                   CHECK (section IN ('warmup', 'main', 'cooldown')),
    notes              TEXT,
    is_custom          BOOLEAN     NOT NULL DEFAULT false,
    catalog_status     TEXT        NOT NULL DEFAULT 'approved'
                                   CHECK (catalog_status IN ('private','pending','approved','rejected')),
    catalog_note       TEXT,
    created_by         UUID        REFERENCES users(id) ON DELETE SET NULL,
    created_at         TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at         TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE INDEX exercises_catalog_status_idx ON exercises(catalog_status);
CREATE INDEX exercises_created_by_idx ON exercises(created_by);

-- +goose Down
DROP TABLE exercises;
