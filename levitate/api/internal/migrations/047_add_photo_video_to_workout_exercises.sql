-- +goose Up
ALTER TABLE workout_exercises
    ADD COLUMN IF NOT EXISTS photo     BYTEA,
    ADD COLUMN IF NOT EXISTS video_url TEXT;

-- +goose Down
ALTER TABLE workout_exercises
    DROP COLUMN IF EXISTS photo,
    DROP COLUMN IF EXISTS video_url;
