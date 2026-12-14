-- +goose Up
ALTER TABLE coach_client_relationships
    ADD COLUMN IF NOT EXISTS initiated_by UUID REFERENCES user_profiles(id) ON DELETE CASCADE;

UPDATE coach_client_relationships
SET initiated_by = coach_user_id
WHERE initiated_by IS NULL;

-- +goose Down
ALTER TABLE coach_client_relationships DROP COLUMN IF EXISTS initiated_by;
