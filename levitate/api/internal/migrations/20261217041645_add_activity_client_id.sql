-- +goose Up
-- A client's own id for a manual activity it creates, so a retried POST (the
-- iOS offline queue, after a reply was lost) finds the row it already made
-- instead of making a second.
ALTER TABLE activities ADD COLUMN IF NOT EXISTS client_id UUID;

CREATE UNIQUE INDEX IF NOT EXISTS activities_user_client_id
    ON activities (user_id, client_id) WHERE client_id IS NOT NULL;

-- +goose Down
DROP INDEX IF EXISTS activities_user_client_id;
ALTER TABLE activities DROP COLUMN IF EXISTS client_id;
