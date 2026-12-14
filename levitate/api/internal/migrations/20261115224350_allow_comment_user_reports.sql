-- +goose Up
-- #2555 (ADR 060): a feed comment (activity_post_comments.id) can be the
-- content target of a user report.
ALTER TABLE user_reports DROP CONSTRAINT IF EXISTS user_reports_content_target_check;
ALTER TABLE user_reports ADD CONSTRAINT user_reports_content_target_check CHECK (
    (content_type IS NULL AND content_id IS NULL)
    OR
    (content_type IN ('workout', 'progression', 'scheduled_workout', 'workout_log', 'comment')
        AND content_id IS NOT NULL)
);

-- +goose Down
DELETE FROM user_reports WHERE content_type = 'comment';
ALTER TABLE user_reports DROP CONSTRAINT IF EXISTS user_reports_content_target_check;
ALTER TABLE user_reports ADD CONSTRAINT user_reports_content_target_check CHECK (
    (content_type IS NULL AND content_id IS NULL)
    OR
    (content_type IN ('workout', 'progression', 'scheduled_workout', 'workout_log')
        AND content_id IS NOT NULL)
);
