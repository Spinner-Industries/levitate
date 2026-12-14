-- +goose Up
CREATE TABLE IF NOT EXISTS deleted_exercises (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    exercise_id UUID NOT NULL,
    name TEXT NOT NULL,
    movement_id UUID,
    movement_name TEXT NOT NULL,
    exercise_type TEXT NOT NULL,
    suggested_sets INT,
    suggested_reps INT,
    resistance_type TEXT,
    weight_type TEXT,
    band_type_id UUID,
    machine_type_id UUID,
    equipment_id UUID,
    is_bilateral BOOLEAN NOT NULL,
    suggested_duration INT,
    suggested_distance DOUBLE PRECISION,
    distance_unit TEXT,
    notes TEXT,
    is_custom BOOLEAN NOT NULL,
    catalog_status TEXT NOT NULL,
    catalog_note TEXT,
    created_by UUID,
    created_at TIMESTAMPTZ NOT NULL,
    updated_at TIMESTAMPTZ NOT NULL,
    soft_deleted_at TIMESTAMPTZ NOT NULL,
    deleted_by UUID NOT NULL,
    deleted_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    deletion_operation_id UUID NOT NULL
);

CREATE INDEX IF NOT EXISTS deleted_exercises_exercise_idx
    ON deleted_exercises (exercise_id);

CREATE INDEX IF NOT EXISTS deleted_exercises_operation_idx
    ON deleted_exercises (deletion_operation_id);

-- +goose Down
DROP TABLE IF EXISTS deleted_exercises;
