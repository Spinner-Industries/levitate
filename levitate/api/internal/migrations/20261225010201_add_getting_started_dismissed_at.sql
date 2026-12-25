-- +goose Up
-- When the user dismissed the getting started card, or the read that found
-- every step done hid it for good. The steps themselves are worked out from
-- the account's rows on every read.
ALTER TABLE user_profiles ADD COLUMN IF NOT EXISTS getting_started_dismissed_at TIMESTAMPTZ;

-- +goose Down
ALTER TABLE user_profiles DROP COLUMN IF EXISTS getting_started_dismissed_at;
