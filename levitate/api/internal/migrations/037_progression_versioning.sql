-- +goose Up
-- Add root_id + version to progressions for append-only versioning.
-- Edits create a new row (same root_id, incremented version); old rows are never mutated.
-- ProgressionEnrollment.progression_id already references a specific version id,
-- so historical enrollments automatically pin to the version in use at enrollment time.

ALTER TABLE progressions ADD COLUMN IF NOT EXISTS root_id UUID;
ALTER TABLE progressions ADD COLUMN IF NOT EXISTS version  INT NOT NULL DEFAULT 1;

-- Backfill: every existing progression becomes version 1 of its own root.
UPDATE progressions SET root_id = id WHERE root_id IS NULL;

ALTER TABLE progressions ALTER COLUMN root_id SET NOT NULL;
ALTER TABLE progressions ALTER COLUMN root_id SET DEFAULT gen_random_uuid();

CREATE INDEX IF NOT EXISTS idx_progressions_root_id ON progressions(root_id);

-- +goose Down
DROP INDEX IF EXISTS idx_progressions_root_id;
ALTER TABLE progressions DROP COLUMN IF EXISTS version;
ALTER TABLE progressions DROP COLUMN IF EXISTS root_id;
