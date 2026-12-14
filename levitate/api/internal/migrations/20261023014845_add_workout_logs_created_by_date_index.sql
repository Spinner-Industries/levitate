-- +goose NO TRANSACTION
-- +goose Up
-- ADR 047: history reports read one user's logs over a date range.
-- CONCURRENTLY, outside a transaction, so the build does not block saves (#3089).
CREATE INDEX CONCURRENTLY IF NOT EXISTS workout_logs_created_by_date_idx ON workout_logs (created_by, date);

-- +goose Down
DROP INDEX IF EXISTS workout_logs_created_by_date_idx;
