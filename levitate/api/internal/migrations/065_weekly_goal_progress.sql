-- +goose Up
ALTER TABLE weekly_goals
    ADD COLUMN goal_type      TEXT NOT NULL DEFAULT 'checkbox',
    ADD COLUMN target_minutes INT;

CREATE TABLE weekly_goal_progress_logs (
    id         UUID        PRIMARY KEY DEFAULT gen_random_uuid(),
    goal_id    UUID        NOT NULL REFERENCES weekly_goals(id) ON DELETE CASCADE,
    week_start DATE        NOT NULL,
    minutes    INT         NOT NULL CHECK (minutes > 0),
    logged_at  TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE INDEX wgpl_goal_week_idx ON weekly_goal_progress_logs (goal_id, week_start DESC);

-- +goose Down
DROP TABLE IF EXISTS weekly_goal_progress_logs;
ALTER TABLE weekly_goals DROP COLUMN IF EXISTS target_minutes;
ALTER TABLE weekly_goals DROP COLUMN IF EXISTS goal_type;
