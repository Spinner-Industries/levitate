-- +goose Up
ALTER TABLE user_profiles ADD COLUMN IF NOT EXISTS terms_accepted_at TIMESTAMPTZ;

-- +goose Down
ALTER TABLE user_profiles DROP COLUMN IF EXISTS terms_accepted_at;
