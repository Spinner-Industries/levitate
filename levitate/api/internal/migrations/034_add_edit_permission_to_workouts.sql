-- +goose Up
-- Add edit_permission to workouts to gate what a user can do during a session.
-- full     = owner-created; can reorder, add, and remove exercises
-- reorder  = purchased/assigned; can reorder but not add/remove
-- skipOnly = purchased/assigned with fixed order; can only log/skip
-- All existing workouts default to 'full' (they are user-owned personalized workouts).

ALTER TABLE workouts
    ADD COLUMN IF NOT EXISTS edit_permission TEXT NOT NULL DEFAULT 'full'
        CHECK (edit_permission IN ('full', 'reorder', 'skipOnly'));

-- +goose Down
ALTER TABLE workouts DROP COLUMN IF EXISTS edit_permission;
