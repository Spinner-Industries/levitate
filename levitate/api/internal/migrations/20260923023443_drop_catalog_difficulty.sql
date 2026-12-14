-- +goose Up
ALTER TABLE movements DROP COLUMN IF EXISTS difficulty;
ALTER TABLE workouts DROP COLUMN IF EXISTS difficulty;
ALTER TABLE deleted_movements DROP COLUMN IF EXISTS difficulty;
ALTER TABLE deleted_workouts DROP COLUMN IF EXISTS difficulty;

-- +goose Down
ALTER TABLE movements ADD COLUMN IF NOT EXISTS difficulty TEXT CHECK (difficulty IN ('beginner', 'intermediate', 'advanced'));
ALTER TABLE workouts ADD COLUMN IF NOT EXISTS difficulty TEXT CHECK (difficulty IN ('beginner', 'intermediate', 'advanced'));
ALTER TABLE deleted_movements ADD COLUMN IF NOT EXISTS difficulty TEXT;
ALTER TABLE deleted_workouts ADD COLUMN IF NOT EXISTS difficulty TEXT;
