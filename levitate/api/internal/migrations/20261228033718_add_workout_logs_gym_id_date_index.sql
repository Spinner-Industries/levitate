-- +goose NO TRANSACTION
-- +goose Up
-- Gym stats read one gym's logs over a date range.
-- CONCURRENTLY, outside a transaction, so the build does not block saves.
CREATE INDEX CONCURRENTLY IF NOT EXISTS workout_logs_gym_id_date_idx ON workout_logs (gym_id, date) WHERE gym_id IS NOT NULL;

-- +goose Down
DROP INDEX IF EXISTS workout_logs_gym_id_date_idx;
