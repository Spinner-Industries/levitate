-- +goose Up
-- ADR 055: a pose is two key frames of a side-view figure, validated in Go.
-- Exercises have no pose of their own; they resolve through family, then movement.
ALTER TABLE movements ADD COLUMN IF NOT EXISTS pose JSONB;
ALTER TABLE movements ADD COLUMN IF NOT EXISTS pose_status TEXT NOT NULL DEFAULT 'generated'
    CHECK (pose_status IN ('generated', 'reviewed'));
ALTER TABLE exercise_families ADD COLUMN IF NOT EXISTS pose JSONB;
ALTER TABLE exercise_families ADD COLUMN IF NOT EXISTS pose_status TEXT NOT NULL DEFAULT 'generated'
    CHECK (pose_status IN ('generated', 'reviewed'));

-- +goose Down
ALTER TABLE exercise_families DROP COLUMN IF EXISTS pose_status;
ALTER TABLE exercise_families DROP COLUMN IF EXISTS pose;
ALTER TABLE movements DROP COLUMN IF EXISTS pose_status;
ALTER TABLE movements DROP COLUMN IF EXISTS pose;
