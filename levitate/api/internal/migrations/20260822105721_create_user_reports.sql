-- +goose Up
CREATE TABLE IF NOT EXISTS user_reports (
    id                           UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    reporter_user_id             UUID NOT NULL REFERENCES user_profiles(id) ON DELETE CASCADE,
    reported_user_id             UUID NOT NULL REFERENCES user_profiles(id) ON DELETE CASCADE,
    coach_client_relationship_id UUID REFERENCES coach_client_relationships(id) ON DELETE SET NULL,
    reason                       TEXT NOT NULL,
    status                       TEXT NOT NULL DEFAULT 'open',
    resolution_action            TEXT,
    created_at                   TIMESTAMPTZ NOT NULL DEFAULT now(),
    resolved_at                  TIMESTAMPTZ,
    CONSTRAINT user_reports_distinct_users_check CHECK (reporter_user_id <> reported_user_id),
    CHECK (
        (status = 'open' AND resolution_action IS NULL AND resolved_at IS NULL)
        OR
        (status = 'resolved' AND resolution_action IS NOT NULL
            AND resolution_action IN ('none', 'block') AND resolved_at IS NOT NULL)
    )
);

-- +goose StatementBegin
DO $$
BEGIN
    IF NOT EXISTS (
        SELECT 1 FROM pg_constraint
        WHERE conrelid = 'user_reports'::regclass
          AND conname = 'user_reports_distinct_users_check'
    ) THEN
        ALTER TABLE user_reports ADD CONSTRAINT user_reports_distinct_users_check
            CHECK (reporter_user_id <> reported_user_id);
    END IF;
END $$;
-- +goose StatementEnd

CREATE UNIQUE INDEX IF NOT EXISTS user_reports_one_open_per_pair_uidx
    ON user_reports (reporter_user_id, reported_user_id) WHERE status = 'open';

-- +goose Down
DROP TABLE IF EXISTS user_reports;
