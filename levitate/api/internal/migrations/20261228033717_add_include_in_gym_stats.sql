-- +goose Up
-- Gym stats count every member's sessions unless they opt out, so it is on by
-- default.
ALTER TABLE user_profiles ADD COLUMN IF NOT EXISTS include_in_gym_stats BOOLEAN NOT NULL DEFAULT true;

-- +goose Down
ALTER TABLE user_profiles DROP COLUMN IF EXISTS include_in_gym_stats;
