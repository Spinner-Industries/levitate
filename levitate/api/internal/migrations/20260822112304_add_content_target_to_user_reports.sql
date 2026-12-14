-- +goose Up
ALTER TABLE user_reports ADD COLUMN IF NOT EXISTS content_type TEXT;
ALTER TABLE user_reports ADD COLUMN IF NOT EXISTS content_id UUID;

-- +goose StatementBegin
DO $$
BEGIN
    IF NOT EXISTS (
        SELECT 1 FROM pg_constraint
        WHERE conrelid = 'user_reports'::regclass
          AND conname = 'user_reports_content_target_check'
    ) THEN
        ALTER TABLE user_reports ADD CONSTRAINT user_reports_content_target_check CHECK (
            (content_type IS NULL AND content_id IS NULL)
            OR
            (content_type IN ('workout', 'progression', 'scheduled_workout', 'workout_log')
                AND content_id IS NOT NULL)
        );
    END IF;
END $$;
-- +goose StatementEnd

ALTER TABLE user_reports DROP CONSTRAINT IF EXISTS user_reports_check;
ALTER TABLE user_reports DROP CONSTRAINT IF EXISTS user_reports_lifecycle_check;
-- +goose StatementBegin
DO $$
BEGIN
    IF NOT EXISTS (
        SELECT 1 FROM pg_constraint
        WHERE conrelid = 'user_reports'::regclass
          AND conname = 'user_reports_lifecycle_check'
    ) THEN
        ALTER TABLE user_reports ADD CONSTRAINT user_reports_lifecycle_check CHECK (
            (status = 'open' AND resolution_action IS NULL AND resolved_at IS NULL)
            OR
            (status = 'resolved' AND resolution_action IN ('none', 'block', 'remove_content')
                AND resolved_at IS NOT NULL
                AND (resolution_action != 'remove_content' OR content_id IS NOT NULL))
        );
    END IF;
END $$;
-- +goose StatementEnd

-- +goose Down
ALTER TABLE user_reports DROP CONSTRAINT IF EXISTS user_reports_lifecycle_check;
ALTER TABLE user_reports DROP CONSTRAINT IF EXISTS user_reports_content_target_check;
ALTER TABLE user_reports DROP COLUMN IF EXISTS content_id;
ALTER TABLE user_reports DROP COLUMN IF EXISTS content_type;
-- +goose StatementBegin
DO $$
BEGIN
    IF NOT EXISTS (
        SELECT 1 FROM pg_constraint
        WHERE conrelid = 'user_reports'::regclass
          AND conname = 'user_reports_lifecycle_check'
    ) THEN
        ALTER TABLE user_reports ADD CONSTRAINT user_reports_lifecycle_check CHECK (
            (status = 'open' AND resolution_action IS NULL AND resolved_at IS NULL)
            OR
            (status = 'resolved' AND resolution_action IN ('none', 'block') AND resolved_at IS NOT NULL)
        );
    END IF;
END $$;
-- +goose StatementEnd
