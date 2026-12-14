-- +goose Up
-- Add root_id + version to workouts for append-only versioning.
-- Edits create a new row (same root_id, incremented version); old rows are never mutated.
-- Logs already reference workout_id, so they automatically point to the version in use at session time.

ALTER TABLE workouts ADD COLUMN IF NOT EXISTS root_id UUID;
ALTER TABLE workouts ADD COLUMN IF NOT EXISTS version  INT NOT NULL DEFAULT 1;

-- Backfill: every existing workout becomes version 1 of its own root.
UPDATE workouts SET root_id = id WHERE root_id IS NULL;

ALTER TABLE workouts ALTER COLUMN root_id SET NOT NULL;
ALTER TABLE workouts ALTER COLUMN root_id SET DEFAULT gen_random_uuid();

CREATE INDEX IF NOT EXISTS idx_workouts_root_id ON workouts(root_id);

-- +goose Down
DROP INDEX IF EXISTS idx_workouts_root_id;
ALTER TABLE workouts DROP COLUMN IF EXISTS version;
ALTER TABLE workouts DROP COLUMN IF EXISTS root_id;
