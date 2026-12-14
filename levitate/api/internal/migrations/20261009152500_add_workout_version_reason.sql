-- +goose Up
-- ADR 031 Task 15: who wrote each workout version and why. 'engine' versions
-- are the adaptive engine's auto-adjustments and always carry the engine's
-- one-sentence reason; 'user' versions are edits and reverts.
ALTER TABLE workouts
    ADD COLUMN IF NOT EXISTS version_author TEXT NOT NULL DEFAULT 'user'
        CHECK (version_author IN ('user', 'engine'));
ALTER TABLE workouts ADD COLUMN IF NOT EXISTS version_reason TEXT;

ALTER TABLE workouts DROP CONSTRAINT IF EXISTS workouts_engine_version_has_reason;
ALTER TABLE workouts ADD CONSTRAINT workouts_engine_version_has_reason
    CHECK (version_author <> 'engine' OR BTRIM(COALESCE(version_reason, '')) <> '');

-- +goose Down
ALTER TABLE workouts DROP CONSTRAINT IF EXISTS workouts_engine_version_has_reason;
ALTER TABLE workouts DROP COLUMN IF EXISTS version_reason;
ALTER TABLE workouts DROP COLUMN IF EXISTS version_author;
