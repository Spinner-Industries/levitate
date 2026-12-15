-- +goose Up
-- A personal workout's lineage can be archived: hidden from My Workouts and
-- the pickers, restorable, its history kept. Every version row of the
-- lineage carries the same value.
ALTER TABLE workouts ADD COLUMN IF NOT EXISTS archived_at TIMESTAMPTZ;

-- +goose Down
ALTER TABLE workouts DROP COLUMN IF EXISTS archived_at;
