-- +goose Up
-- user_workout_library tracks professional workouts a user has added from the marketplace
-- or that a trainer has assigned to them. Entries identify a workout lineage by root_id
-- so the user always sees the latest published version of the workout.

CREATE TABLE user_workout_library (
    id              UUID        PRIMARY KEY DEFAULT gen_random_uuid(),
    user_id         UUID        NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    workout_root_id UUID        NOT NULL,
    source          TEXT        NOT NULL DEFAULT 'marketplace'
                                CHECK (source IN ('marketplace', 'assigned')),
    assigned_by     UUID        REFERENCES users(id) ON DELETE SET NULL,
    created_at      TIMESTAMPTZ NOT NULL DEFAULT now(),
    UNIQUE (user_id, workout_root_id)
);

CREATE INDEX user_workout_library_user_id_idx ON user_workout_library(user_id);

-- +goose Down
DROP INDEX IF EXISTS user_workout_library_user_id_idx;
DROP TABLE IF EXISTS user_workout_library;
