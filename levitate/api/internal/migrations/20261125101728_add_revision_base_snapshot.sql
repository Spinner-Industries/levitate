-- +goose Up
-- #2819: a revision records the movement's content as it stood when the edit
-- was submitted, so approving it applies only the fields the submitter changed
-- and refuses a field someone else changed in the meantime. Rows from before
-- this have base_captured = false and keep the old copy-every-field approval.
ALTER TABLE movement_revisions ADD COLUMN IF NOT EXISTS base_captured BOOLEAN NOT NULL DEFAULT false;
ALTER TABLE movement_revisions ADD COLUMN IF NOT EXISTS base_notes TEXT;
ALTER TABLE movement_revisions ADD COLUMN IF NOT EXISTS base_instructions JSONB;
ALTER TABLE movement_revisions ADD COLUMN IF NOT EXISTS base_common_mistakes TEXT;
ALTER TABLE movement_revisions ADD COLUMN IF NOT EXISTS base_cues TEXT;

-- +goose Down
ALTER TABLE movement_revisions DROP COLUMN IF EXISTS base_cues;
ALTER TABLE movement_revisions DROP COLUMN IF EXISTS base_common_mistakes;
ALTER TABLE movement_revisions DROP COLUMN IF EXISTS base_instructions;
ALTER TABLE movement_revisions DROP COLUMN IF EXISTS base_notes;
ALTER TABLE movement_revisions DROP COLUMN IF EXISTS base_captured;
