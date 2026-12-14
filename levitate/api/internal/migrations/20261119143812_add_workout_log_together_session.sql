-- +goose NO TRANSACTION
-- +goose Up
-- Each person in a together session saves their own log;
-- this ties the logs together. A post's trained_with is computed from it.
ALTER TABLE workout_logs ADD COLUMN IF NOT EXISTS together_session_id UUID
    REFERENCES together_sessions(id) ON DELETE SET NULL;
-- CONCURRENTLY, outside a transaction, so the build does not block saves.
CREATE INDEX CONCURRENTLY IF NOT EXISTS workout_logs_together_session_idx ON workout_logs (together_session_id)
    WHERE together_session_id IS NOT NULL;

-- +goose Down
DROP INDEX IF EXISTS workout_logs_together_session_idx;
ALTER TABLE workout_logs DROP COLUMN IF EXISTS together_session_id;
