-- +goose Up
-- #2568 (ADR 060): sharing a session's card with the follower toggle off still
-- makes a post, for the /w/<id> link, but a private one: no one else sees it
-- in the app, and the share-card page shows it only if the author's
-- public_cards is on. Sharing the log to followers later makes it public.
ALTER TABLE activity_posts ADD COLUMN IF NOT EXISTS is_private BOOLEAN NOT NULL DEFAULT false;

-- +goose Down
ALTER TABLE activity_posts DROP COLUMN IF EXISTS is_private;
