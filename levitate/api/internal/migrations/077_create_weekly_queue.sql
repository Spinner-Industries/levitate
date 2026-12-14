-- +goose Up

CREATE TABLE recurring_workouts (
    id             UUID        PRIMARY KEY DEFAULT gen_random_uuid(),
    user_id        UUID        NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    workout_id     UUID        REFERENCES workouts(id) ON DELETE SET NULL,
    times_per_week INT         NOT NULL DEFAULT 1 CHECK (times_per_week BETWEEN 1 AND 7),
    sort_order     INT         NOT NULL DEFAULT 0,
    created_at     TIMESTAMPTZ NOT NULL DEFAULT now(),
    archived_at    TIMESTAMPTZ
);

CREATE INDEX recurring_workouts_user_idx ON recurring_workouts (user_id);

CREATE TABLE weekly_queue_items (
    id           UUID        PRIMARY KEY DEFAULT gen_random_uuid(),
    user_id      UUID        NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    workout_id   UUID        REFERENCES workouts(id) ON DELETE SET NULL,
    week_start   DATE        NOT NULL,
    recurring_id UUID        REFERENCES recurring_workouts(id) ON DELETE SET NULL,
    created_at   TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE INDEX weekly_queue_items_user_week_idx ON weekly_queue_items (user_id, week_start);

-- Tracks which (user, week) pairs have already been seeded from recurring_workouts,
-- so auto-population is idempotent even if the user deletes items.
CREATE TABLE weekly_queue_seeded (
    user_id    UUID NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    week_start DATE NOT NULL,
    PRIMARY KEY (user_id, week_start)
);

-- +goose Down
DROP TABLE IF EXISTS weekly_queue_seeded;
DROP TABLE IF EXISTS weekly_queue_items;
DROP TABLE IF EXISTS recurring_workouts;
