-- +goose Up
-- #2573 (ADR 060): the friends-only weekly board shows a user only once they
-- have joined it, so it is off by default.
ALTER TABLE user_profiles ADD COLUMN IF NOT EXISTS board_opt_in BOOLEAN NOT NULL DEFAULT false;

-- +goose Down
ALTER TABLE user_profiles DROP COLUMN IF EXISTS board_opt_in;
