-- +goose Up
CREATE TABLE IF NOT EXISTS deleted_workouts (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    workout_id UUID NOT NULL,
    name TEXT NOT NULL,
    workout_type TEXT NOT NULL,
    default_session_mode TEXT NOT NULL,
    default_rest_duration INT NOT NULL,
    setup_duration INT NOT NULL,
    notes TEXT,
    sport_id UUID,
    sport_name TEXT,
    created_by UUID,
    root_id UUID NOT NULL,
    version INT NOT NULL,
    edit_permission TEXT NOT NULL,
    catalog_status TEXT NOT NULL,
    catalog_note TEXT,
    difficulty TEXT,
    created_at TIMESTAMPTZ NOT NULL,
    updated_at TIMESTAMPTZ NOT NULL,
    soft_deleted_at TIMESTAMPTZ NOT NULL,
    deleted_by UUID NOT NULL,
    deleted_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    deletion_operation_id UUID NOT NULL
);

CREATE INDEX IF NOT EXISTS deleted_workouts_workout_idx ON deleted_workouts (workout_id);
CREATE INDEX IF NOT EXISTS deleted_workouts_operation_idx ON deleted_workouts (deletion_operation_id);

-- +goose Down
DROP TABLE IF EXISTS deleted_workouts;
