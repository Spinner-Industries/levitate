-- +goose Up
ALTER TABLE deleted_exercises ALTER COLUMN soft_deleted_at DROP NOT NULL;

CREATE TABLE IF NOT EXISTS deleted_movements (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    movement_id UUID NOT NULL,
    name TEXT NOT NULL,
    category TEXT NOT NULL,
    icon TEXT NOT NULL,
    video_url TEXT,
    notes TEXT,
    photo BYTEA,
    is_custom BOOLEAN NOT NULL,
    catalog_status TEXT NOT NULL,
    catalog_note TEXT,
    slug TEXT,
    difficulty TEXT,
    instructions JSONB,
    secondary_muscles JSONB,
    equipment JSONB,
    common_mistakes TEXT,
    cues TEXT,
    force_type TEXT,
    mechanics TEXT,
    status TEXT NOT NULL,
    current_revision_id UUID,
    created_by UUID,
    created_at TIMESTAMPTZ NOT NULL,
    updated_at TIMESTAMPTZ NOT NULL,
    soft_deleted_at TIMESTAMPTZ NOT NULL,
    deleted_by UUID NOT NULL,
    deleted_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    deletion_operation_id UUID NOT NULL
);

CREATE INDEX IF NOT EXISTS deleted_movements_movement_idx ON deleted_movements (movement_id);
CREATE INDEX IF NOT EXISTS deleted_movements_operation_idx ON deleted_movements (deletion_operation_id);

-- +goose Down
DROP TABLE IF EXISTS deleted_movements;
-- A cascade movement delete archives live exercises too, with no soft-delete
-- time; use the archive time so the archive survives the rollback.
UPDATE deleted_exercises SET soft_deleted_at = deleted_at WHERE soft_deleted_at IS NULL;
ALTER TABLE deleted_exercises ALTER COLUMN soft_deleted_at SET NOT NULL;
