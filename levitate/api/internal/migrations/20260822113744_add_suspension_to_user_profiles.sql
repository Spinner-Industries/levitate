-- +goose Up
ALTER TABLE user_profiles ADD COLUMN IF NOT EXISTS suspended_at TIMESTAMPTZ;
ALTER TABLE user_profiles ADD COLUMN IF NOT EXISTS suspension_reason TEXT;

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
            (status = 'resolved' AND resolution_action IN ('none', 'block', 'remove_content', 'suspend_user')
                AND resolved_at IS NOT NULL
                AND (resolution_action != 'remove_content' OR content_id IS NOT NULL))
        );
    END IF;
END $$;
-- +goose StatementEnd

-- +goose Down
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
ALTER TABLE user_profiles DROP COLUMN IF EXISTS suspension_reason;
ALTER TABLE user_profiles DROP COLUMN IF EXISTS suspended_at;
