-- +goose NO TRANSACTION
-- +goose Up
-- #3102: the app sends a client-generated id with each workout log it saves,
-- so a Save retried after a timeout (the first attempt having committed)
-- returns the stored log instead of inserting a second one. Logs saved without
-- an id stay NULL and are left out of the index.
ALTER TABLE workout_logs ADD COLUMN IF NOT EXISTS client_log_id UUID;
-- CONCURRENTLY, outside a transaction, so the build does not block saves (#3089).
CREATE UNIQUE INDEX CONCURRENTLY IF NOT EXISTS workout_logs_created_by_client_log_id_key
    ON workout_logs (created_by, client_log_id) WHERE client_log_id IS NOT NULL;

-- +goose Down
DROP INDEX IF EXISTS workout_logs_created_by_client_log_id_key;
ALTER TABLE workout_logs DROP COLUMN IF EXISTS client_log_id;
