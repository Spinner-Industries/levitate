-- +goose Up
-- The admin queue counts the blocks against an account, and a block counts
-- them to decide whether to tell the admins (#3403).
CREATE INDEX IF NOT EXISTS user_blocks_blocked_user_idx ON user_blocks (blocked_user_id);

-- +goose Down
DROP INDEX IF EXISTS user_blocks_blocked_user_idx;
