-- +goose Up
-- ADR 031 (#1660): an open engine suggestion is closed when a newer version of
-- its workout is written. It points at the old version's exercise, so it can
-- no longer be shown or answered; superseded_at records that it was closed
-- without a decision, which keeps it out of the open set and the rates.
ALTER TABLE engine_suggestions ADD COLUMN IF NOT EXISTS superseded_at TIMESTAMPTZ;

-- Close the suggestions already stranded on replaced versions.
UPDATE engine_suggestions es SET superseded_at = now()
WHERE es.decision IS NULL AND es.superseded_at IS NULL
  AND EXISTS (SELECT 1 FROM workouts w JOIN workouts l ON l.root_id = w.root_id AND l.version > w.version
              WHERE w.id = es.workout_id);

-- +goose Down
ALTER TABLE engine_suggestions DROP COLUMN IF EXISTS superseded_at;
