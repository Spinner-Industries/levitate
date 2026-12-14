-- +goose Up
CREATE TABLE fitness_goals (
    id          UUID        PRIMARY KEY DEFAULT gen_random_uuid(),
    user_id     UUID        NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    title       TEXT        NOT NULL,
    category    TEXT        NOT NULL,
    target_date DATE        NOT NULL,
    notes       TEXT,
    status      TEXT        NOT NULL DEFAULT 'active',
    created_at  TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at  TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE INDEX fitness_goals_user_idx ON fitness_goals (user_id);

-- +goose Down
DROP TABLE IF EXISTS fitness_goals;
