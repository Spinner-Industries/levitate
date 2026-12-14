-- +goose Up
-- ADR 031 Task 7: one whole-session effort rating. A 0–10 scale rather than
-- RIR because it describes the whole session, not closeness to failure on a
-- set. Nullable: the finish-screen prompt is skippable and older clients send
-- none. Session load (session_rpe × duration_seconds / 60) is derived on read,
-- never stored.
ALTER TABLE workout_logs ADD COLUMN IF NOT EXISTS session_rpe SMALLINT
    CHECK (session_rpe BETWEEN 0 AND 10);

-- +goose Down
ALTER TABLE workout_logs DROP COLUMN IF EXISTS session_rpe;
