-- +goose Up
CREATE TABLE fitness_plans (
    id           UUID        PRIMARY KEY DEFAULT gen_random_uuid(),
    user_id      UUID        NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    feedback     TEXT,
    plan_data    JSONB       NOT NULL,
    generated_at TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE INDEX fitness_plans_user_generated_idx ON fitness_plans (user_id, generated_at DESC);

-- +goose Down
DROP TABLE IF EXISTS fitness_plans;
