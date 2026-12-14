-- +goose Up
-- #2554 (ADR 060): an activity post shares one workout log with the author's
-- followers. Its numbers are computed from the log at read time, so the post
-- holds only the caption; deleting the log deletes the post.
CREATE TABLE IF NOT EXISTS activity_posts (
    id             UUID        PRIMARY KEY DEFAULT gen_random_uuid(),
    user_id        UUID        NOT NULL REFERENCES user_profiles(id) ON DELETE CASCADE,
    workout_log_id UUID        NOT NULL UNIQUE REFERENCES workout_logs(id) ON DELETE CASCADE,
    caption        TEXT,
    created_at     TIMESTAMPTZ NOT NULL DEFAULT now()
);

-- The feed and a profile's posts page newest first by (created_at, id).
CREATE INDEX IF NOT EXISTS activity_posts_user_created_idx ON activity_posts (user_id, created_at DESC, id DESC);

-- Fist bumps (one per user per post) and comments. Each post carries their
-- counts and the viewer's reaction; #2555 adds the endpoints that write them.
CREATE TABLE IF NOT EXISTS activity_post_reactions (
    post_id    UUID        NOT NULL REFERENCES activity_posts(id) ON DELETE CASCADE,
    user_id    UUID        NOT NULL REFERENCES user_profiles(id) ON DELETE CASCADE,
    kind       TEXT        NOT NULL DEFAULT 'fist_bump' CHECK (kind IN ('fist_bump')),
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    PRIMARY KEY (post_id, user_id)
);

CREATE TABLE IF NOT EXISTS activity_post_comments (
    id         UUID        PRIMARY KEY DEFAULT gen_random_uuid(),
    post_id    UUID        NOT NULL REFERENCES activity_posts(id) ON DELETE CASCADE,
    user_id    UUID        NOT NULL REFERENCES user_profiles(id) ON DELETE CASCADE,
    body       TEXT        NOT NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE INDEX IF NOT EXISTS activity_post_comments_post_created_idx ON activity_post_comments (post_id, created_at);

-- The finish screen's 'Share to followers' toggle starts from this. Off by
-- default: a session is shared only once its author has chosen to.
ALTER TABLE user_profiles ADD COLUMN IF NOT EXISTS share_workouts_by_default BOOLEAN NOT NULL DEFAULT false;

-- +goose Down
ALTER TABLE user_profiles DROP COLUMN IF EXISTS share_workouts_by_default;
DROP TABLE IF EXISTS activity_post_comments;
DROP TABLE IF EXISTS activity_post_reactions;
DROP TABLE IF EXISTS activity_posts;
