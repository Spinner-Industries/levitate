-- +goose Up
ALTER TABLE workouts ADD COLUMN IF NOT EXISTS difficulty TEXT CHECK (difficulty IN ('beginner', 'intermediate', 'advanced'));

-- +goose Down
ALTER TABLE workouts DROP COLUMN IF EXISTS difficulty;
