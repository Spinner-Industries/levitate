-- +goose Up
CREATE TABLE IF NOT EXISTS weekly_goals (
    id          UUID        PRIMARY KEY DEFAULT gen_random_uuid(),
    user_id     UUID        NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    name        TEXT        NOT NULL,
    workout_id  UUID        REFERENCES workouts(id) ON DELETE SET NULL,
    sort_order  INT         NOT NULL DEFAULT 0,
    created_at  TIMESTAMPTZ NOT NULL DEFAULT now(),
    archived_at TIMESTAMPTZ
);

CREATE INDEX weekly_goals_user_idx ON weekly_goals (user_id);

CREATE TABLE IF NOT EXISTS weekly_goal_completions (
    id           UUID        PRIMARY KEY DEFAULT gen_random_uuid(),
    goal_id      UUID        NOT NULL REFERENCES weekly_goals(id) ON DELETE CASCADE,
    week_start   DATE        NOT NULL,
    completed_at TIMESTAMPTZ,
    rolled_over  BOOL        NOT NULL DEFAULT false,
    UNIQUE (goal_id, week_start)
);

CREATE INDEX weekly_goal_completions_goal_week_idx ON weekly_goal_completions (goal_id, week_start DESC);

-- +goose Down
DROP TABLE IF EXISTS weekly_goal_completions;
DROP TABLE IF EXISTS weekly_goals;
