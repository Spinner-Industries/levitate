-- +goose Up
ALTER TABLE exercises ADD COLUMN IF NOT EXISTS deleted_at timestamptz;
ALTER TABLE movements ADD COLUMN IF NOT EXISTS deleted_at timestamptz;
ALTER TABLE workouts ADD COLUMN IF NOT EXISTS deleted_at timestamptz;

-- +goose Down
ALTER TABLE workouts DROP COLUMN IF EXISTS deleted_at;
ALTER TABLE movements DROP COLUMN IF EXISTS deleted_at;
ALTER TABLE exercises DROP COLUMN IF EXISTS deleted_at;
