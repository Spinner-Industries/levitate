-- +goose Up
ALTER TABLE workouts
    ADD COLUMN IF NOT EXISTS catalog_status TEXT NOT NULL DEFAULT 'approved'
        CHECK (catalog_status IN ('private','pending','approved','rejected'));

-- +goose Down
ALTER TABLE workouts DROP COLUMN IF EXISTS catalog_status;
