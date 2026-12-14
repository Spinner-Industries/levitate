-- +goose Up
-- Badge tiers a user has earned (ADR 052). A row is only the fact that a tier
-- was crossed, when, and by which workout; progress is always recomputed from
-- history. subject is the history_key for per-movement badges and '' otherwise,
-- so the unique index can make evaluation an ON CONFLICT DO NOTHING insert.
-- Deleting the workout log keeps the badge.
CREATE TABLE IF NOT EXISTS user_badges (
    id             UUID        PRIMARY KEY DEFAULT gen_random_uuid(),
    user_id        UUID        NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    badge_key      TEXT        NOT NULL,
    subject        TEXT        NOT NULL DEFAULT '',
    tier           INT         NOT NULL,
    earned_at      TIMESTAMPTZ NOT NULL,
    workout_log_id UUID        REFERENCES workout_logs(id) ON DELETE SET NULL,
    created_at     TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE UNIQUE INDEX IF NOT EXISTS user_badges_user_badge_subject_tier_idx
    ON user_badges (user_id, badge_key, subject, tier);

-- +goose Down
DROP TABLE IF EXISTS user_badges;
