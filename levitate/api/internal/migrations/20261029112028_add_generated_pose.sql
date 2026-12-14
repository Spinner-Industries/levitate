-- +goose Up
-- #2255: the editor's "revert to generated" needs the generated pose after a
-- reviewed save has replaced it. Saving a pose as generated also sets this.
ALTER TABLE movements ADD COLUMN IF NOT EXISTS generated_pose JSONB;
ALTER TABLE exercise_families ADD COLUMN IF NOT EXISTS generated_pose JSONB;
UPDATE movements SET generated_pose = pose
    WHERE generated_pose IS NULL AND pose IS NOT NULL AND pose_status = 'generated';
UPDATE exercise_families SET generated_pose = pose
    WHERE generated_pose IS NULL AND pose IS NOT NULL AND pose_status = 'generated';

-- +goose Down
ALTER TABLE exercise_families DROP COLUMN IF EXISTS generated_pose;
ALTER TABLE movements DROP COLUMN IF EXISTS generated_pose;
