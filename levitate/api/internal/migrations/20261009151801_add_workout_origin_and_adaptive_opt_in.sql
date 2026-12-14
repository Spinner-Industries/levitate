-- +goose Up
-- ADR 031 Task 14: where a workout came from, and whether the adaptive engine
-- may write new versions of it. adaptive_enabled defaults to true only for
-- origin = 'ai' (set by the store on insert); everything else is
-- suggestion-only until the user opts in. source_root_id links a user's copy
-- of a marketplace or coach workout to the trainer's lineage, which the engine
-- never writes to: a professional (marketplace) row can never be adaptive.
ALTER TABLE workouts
    ADD COLUMN IF NOT EXISTS origin TEXT NOT NULL DEFAULT 'user'
        CHECK (origin IN ('user', 'ai', 'marketplace', 'coach'));
ALTER TABLE workouts ADD COLUMN IF NOT EXISTS adaptive_enabled BOOLEAN NOT NULL DEFAULT false;
ALTER TABLE workouts ADD COLUMN IF NOT EXISTS source_root_id UUID;

ALTER TABLE workouts DROP CONSTRAINT IF EXISTS workouts_professional_not_adaptive;
ALTER TABLE workouts ADD CONSTRAINT workouts_professional_not_adaptive
    CHECK (workout_type <> 'professional' OR NOT adaptive_enabled);

CREATE INDEX IF NOT EXISTS idx_workouts_created_by_source_root
    ON workouts (created_by, source_root_id) WHERE source_root_id IS NOT NULL;

-- Conservative backfill: catalog listings are marketplace; every other existing
-- row stays 'user'. No existing workout is opted in.
UPDATE workouts SET origin = 'marketplace' WHERE workout_type = 'professional' AND origin = 'user';

-- +goose Down
DROP INDEX IF EXISTS idx_workouts_created_by_source_root;
ALTER TABLE workouts DROP CONSTRAINT IF EXISTS workouts_professional_not_adaptive;
ALTER TABLE workouts DROP COLUMN IF EXISTS source_root_id;
ALTER TABLE workouts DROP COLUMN IF EXISTS adaptive_enabled;
ALTER TABLE workouts DROP COLUMN IF EXISTS origin;
