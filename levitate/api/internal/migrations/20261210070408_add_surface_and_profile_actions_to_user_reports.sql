-- +goose Up
-- #3404: a report names the surface it was made from (a profile, its photo, a
-- post, a comment, or coaching), a feed post (activity_posts.id) can be its
-- content target, and an admin can resolve one by removing the reported
-- user's profile photo or clearing their bio.
ALTER TABLE user_reports ADD COLUMN IF NOT EXISTS surface TEXT;
UPDATE user_reports SET surface = CASE
    WHEN content_type = 'comment' THEN 'comment'
    WHEN content_type IS NOT NULL OR coach_client_relationship_id IS NOT NULL THEN 'coaching'
    ELSE 'profile'
END
WHERE surface IS NULL;
ALTER TABLE user_reports ALTER COLUMN surface SET DEFAULT 'profile';
ALTER TABLE user_reports ALTER COLUMN surface SET NOT NULL;

ALTER TABLE user_reports DROP CONSTRAINT IF EXISTS user_reports_surface_check;
ALTER TABLE user_reports ADD CONSTRAINT user_reports_surface_check CHECK (
    surface IN ('profile', 'photo', 'post', 'comment', 'coaching')
);

ALTER TABLE user_reports DROP CONSTRAINT IF EXISTS user_reports_content_target_check;
ALTER TABLE user_reports ADD CONSTRAINT user_reports_content_target_check CHECK (
    (content_type IS NULL AND content_id IS NULL)
    OR
    (content_type IN ('workout', 'progression', 'scheduled_workout', 'workout_log', 'comment', 'post')
        AND content_id IS NOT NULL)
);

ALTER TABLE user_reports DROP CONSTRAINT IF EXISTS user_reports_lifecycle_check;
ALTER TABLE user_reports ADD CONSTRAINT user_reports_lifecycle_check CHECK (
    (status = 'open' AND resolution_action IS NULL AND resolved_at IS NULL)
    OR
    (status = 'resolved'
        AND resolution_action IN ('none', 'block', 'remove_content', 'suspend_user', 'remove_photo', 'clear_bio')
        AND resolved_at IS NOT NULL
        AND (resolution_action != 'remove_content' OR content_id IS NOT NULL))
);

-- +goose Down
DELETE FROM user_reports WHERE content_type = 'post' OR resolution_action IN ('remove_photo', 'clear_bio');
ALTER TABLE user_reports DROP CONSTRAINT IF EXISTS user_reports_lifecycle_check;
ALTER TABLE user_reports ADD CONSTRAINT user_reports_lifecycle_check CHECK (
    (status = 'open' AND resolution_action IS NULL AND resolved_at IS NULL)
    OR
    (status = 'resolved' AND resolution_action IN ('none', 'block', 'remove_content', 'suspend_user')
        AND resolved_at IS NOT NULL
        AND (resolution_action != 'remove_content' OR content_id IS NOT NULL))
);
ALTER TABLE user_reports DROP CONSTRAINT IF EXISTS user_reports_content_target_check;
ALTER TABLE user_reports ADD CONSTRAINT user_reports_content_target_check CHECK (
    (content_type IS NULL AND content_id IS NULL)
    OR
    (content_type IN ('workout', 'progression', 'scheduled_workout', 'workout_log', 'comment')
        AND content_id IS NOT NULL)
);
ALTER TABLE user_reports DROP CONSTRAINT IF EXISTS user_reports_surface_check;
ALTER TABLE user_reports DROP COLUMN IF EXISTS surface;
