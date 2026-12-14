-- +goose Up
-- #2547 (ADR 060): one-way follows. A follow of a profile with
-- follow_approval on starts 'pending' (a follow request) and becomes 'active'
-- when accepted; a declined request is deleted. A block in either direction
-- deletes the rows both ways.
CREATE TABLE IF NOT EXISTS user_follows (
    id          UUID        PRIMARY KEY DEFAULT gen_random_uuid(),
    follower_id UUID        NOT NULL REFERENCES user_profiles(id) ON DELETE CASCADE,
    followee_id UUID        NOT NULL REFERENCES user_profiles(id) ON DELETE CASCADE,
    status      TEXT        NOT NULL CHECK (status IN ('pending', 'active')),
    created_at  TIMESTAMPTZ NOT NULL DEFAULT now(),
    accepted_at TIMESTAMPTZ,
    UNIQUE (follower_id, followee_id),
    CHECK (follower_id <> followee_id)
);

-- Followers lists and incoming requests read by followee and status; the
-- unique constraint already serves lookups by follower.
CREATE INDEX IF NOT EXISTS user_follows_followee_status_idx ON user_follows (followee_id, status);
CREATE INDEX IF NOT EXISTS user_follows_follower_status_idx ON user_follows (follower_id, status);

-- +goose Down
DROP TABLE IF EXISTS user_follows;
