-- +goose Up

-- fitness_goals: make notes NOT NULL DEFAULT '' and add composite index
UPDATE fitness_goals SET notes = '' WHERE notes IS NULL;
ALTER TABLE fitness_goals
    ALTER COLUMN notes SET NOT NULL,
    ALTER COLUMN notes SET DEFAULT '';
DROP INDEX IF EXISTS fitness_goals_user_idx;
CREATE INDEX fitness_goals_user_status_idx ON fitness_goals (user_id, status);

-- fitness_plans: drop old schema, recreate per spec
DROP TABLE IF EXISTS fitness_plans;
CREATE TABLE fitness_plans (
    id           UUID        PRIMARY KEY DEFAULT gen_random_uuid(),
    user_id      UUID        NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    generated_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    plan_summary TEXT        NOT NULL,
    feedback     TEXT        NOT NULL DEFAULT '',
    status       TEXT        NOT NULL DEFAULT 'draft',
    goal_ids     JSONB       NOT NULL
);
CREATE INDEX fitness_plans_user_status_idx ON fitness_plans (user_id, status);

-- fitness_plan_weeks: new table
CREATE TABLE fitness_plan_weeks (
    id          UUID        PRIMARY KEY DEFAULT gen_random_uuid(),
    plan_id     UUID        NOT NULL REFERENCES fitness_plans(id) ON DELETE CASCADE,
    week_number INT         NOT NULL,
    week_start  DATE        NOT NULL,
    focus       TEXT        NOT NULL,
    rationale   TEXT        NOT NULL,
    sessions    JSONB       NOT NULL,
    approved_at TIMESTAMPTZ,
    UNIQUE(plan_id, week_number)
);

-- +goose Down
DROP TABLE IF EXISTS fitness_plan_weeks;
DROP TABLE IF EXISTS fitness_plans;
CREATE TABLE fitness_plans (
    id           UUID        PRIMARY KEY DEFAULT gen_random_uuid(),
    user_id      UUID        NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    feedback     TEXT,
    plan_data    JSONB       NOT NULL,
    generated_at TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE INDEX fitness_plans_user_generated_idx ON fitness_plans (user_id, generated_at DESC);
ALTER TABLE fitness_goals
    ALTER COLUMN notes DROP NOT NULL,
    ALTER COLUMN notes DROP DEFAULT;
DROP INDEX IF EXISTS fitness_goals_user_status_idx;
CREATE INDEX fitness_goals_user_idx ON fitness_goals (user_id);
