-- +goose Up
-- ADR 031 Task 16: when the user started resistance training, supplied by the
-- user and editable in settings. Training age (whole months since this date)
-- picks the load-progression band; missing or future dates read as beginner.
ALTER TABLE user_profiles ADD COLUMN IF NOT EXISTS resistance_training_started_on DATE;

-- +goose Down
ALTER TABLE user_profiles DROP COLUMN IF EXISTS resistance_training_started_on;
