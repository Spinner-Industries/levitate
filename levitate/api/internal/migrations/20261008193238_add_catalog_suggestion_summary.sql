-- +goose Up
ALTER TABLE catalog_suggestions ADD COLUMN IF NOT EXISTS summary TEXT;

-- +goose Down
ALTER TABLE catalog_suggestions DROP COLUMN IF EXISTS summary;
