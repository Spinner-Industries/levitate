-- +goose Up
-- A standing weekly dose the user plans by: "step-downs 2-3 a week", "legs 3
-- days a week". The subject is a movement, an exercise family, a body area
-- (one of the areas the week-plan totals bucket by) or a muscle group;
-- exactly the reference column for its kind is set. Separate from
-- weekly_goals, which counts minutes and workouts for the app.
CREATE TABLE IF NOT EXISTS weekly_training_targets (
    id           UUID        PRIMARY KEY DEFAULT gen_random_uuid(),
    user_id      UUID        NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    kind         TEXT        NOT NULL CHECK (kind IN ('movement', 'family', 'body_area', 'muscle_group')),
    movement_id  UUID        REFERENCES movements(id) ON DELETE CASCADE,
    family_id    UUID        REFERENCES exercise_families(id) ON DELETE CASCADE,
    body_area    TEXT,
    muscle_group TEXT,
    unit         TEXT        NOT NULL CHECK (unit IN ('sessions', 'sets')),
    min_per_week INT         CHECK (min_per_week >= 0),
    max_per_week INT         CHECK (max_per_week >= 0),
    notes        TEXT,
    created_at   TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at   TIMESTAMPTZ NOT NULL DEFAULT now(),
    CONSTRAINT weekly_training_targets_subject CHECK (
        (kind = 'movement')::int + (movement_id IS NOT NULL)::int <> 1
        AND (kind = 'family')::int + (family_id IS NOT NULL)::int <> 1
        AND (kind = 'body_area')::int + (body_area IS NOT NULL)::int <> 1
        AND (kind = 'muscle_group')::int + (muscle_group IS NOT NULL)::int <> 1
    ),
    CONSTRAINT weekly_training_targets_bounds CHECK (
        (min_per_week IS NOT NULL OR max_per_week IS NOT NULL)
        AND (min_per_week IS NULL OR max_per_week IS NULL OR min_per_week <= max_per_week)
    )
);

-- One target per user, subject and unit.
CREATE UNIQUE INDEX IF NOT EXISTS weekly_training_targets_user_subject_unit
    ON weekly_training_targets (user_id, kind, COALESCE(movement_id::text, family_id::text, body_area, muscle_group), unit);

-- +goose Down
DROP TABLE IF EXISTS weekly_training_targets;
