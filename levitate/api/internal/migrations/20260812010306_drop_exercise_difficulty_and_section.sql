-- +goose Up
ALTER TABLE exercises DROP COLUMN IF EXISTS difficulty;
ALTER TABLE exercises DROP COLUMN IF EXISTS section;

-- +goose Down
ALTER TABLE exercises ADD COLUMN IF NOT EXISTS difficulty TEXT NOT NULL DEFAULT 'intermediate';
ALTER TABLE exercises ADD COLUMN IF NOT EXISTS section TEXT NOT NULL DEFAULT 'main';
