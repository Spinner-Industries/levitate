-- +goose Up

-- Lifetime free-tier AI allowance counters. These are deliberately NOT keyed by
-- month (unlike ai_usage): free users get a one-time allowance that never resets,
-- so giving away a taste of AI never becomes a recurring cost. Paid tiers continue
-- to use the monthly ai_usage budget.
ALTER TABLE user_profiles ADD COLUMN IF NOT EXISTS free_nudges_used INT NOT NULL DEFAULT 0;
ALTER TABLE user_profiles ADD COLUMN IF NOT EXISTS free_chats_used  INT NOT NULL DEFAULT 0;

-- +goose Down

ALTER TABLE user_profiles DROP COLUMN IF EXISTS free_nudges_used;
ALTER TABLE user_profiles DROP COLUMN IF EXISTS free_chats_used;
