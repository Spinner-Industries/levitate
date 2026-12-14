-- +goose Up
CREATE TABLE IF NOT EXISTS user_blocks (
    id              UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    blocker_user_id UUID NOT NULL REFERENCES user_profiles(id) ON DELETE CASCADE,
    blocked_user_id UUID NOT NULL REFERENCES user_profiles(id) ON DELETE CASCADE,
    created_at      TIMESTAMPTZ NOT NULL DEFAULT now(),
    UNIQUE (blocker_user_id, blocked_user_id),
    CHECK (blocker_user_id <> blocked_user_id)
);

-- +goose Down
DROP TABLE IF EXISTS user_blocks;
