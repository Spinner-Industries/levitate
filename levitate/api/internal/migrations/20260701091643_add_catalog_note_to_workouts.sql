-- +goose Up
ALTER TABLE workouts
    ADD COLUMN IF NOT EXISTS catalog_note TEXT;

-- +goose Down
ALTER TABLE workouts DROP COLUMN IF EXISTS catalog_note;
