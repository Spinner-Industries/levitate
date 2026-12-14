-- +goose Up
CREATE INDEX IF NOT EXISTS workouts_catalog_status_idx ON workouts(catalog_status);

-- +goose Down
DROP INDEX IF EXISTS workouts_catalog_status_idx;
