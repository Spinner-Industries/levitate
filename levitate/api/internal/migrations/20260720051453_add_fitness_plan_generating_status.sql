-- +goose Up
-- Async plan generation (see #686): a plan row is created up-front with
-- status='generating', then flipped to 'active' on success or 'failed' on error.
-- `error` holds the user-safe failure message for a 'failed' plan.
--
-- No CHECK constraint change is needed: fitness_plans.status is a bare TEXT
-- column (see 063_fitness_schema_v2.sql), so the new 'generating' / 'failed'
-- values are already accepted. This migration only adds the error column.
ALTER TABLE fitness_plans ADD COLUMN IF NOT EXISTS error TEXT;

-- Enforce "at most one in-flight generation per user" in the database, so the
-- one-at-a-time guard is atomic (the SELECT-then-INSERT check in the handler
-- has a TOCTOU race under concurrent POST /generate). A partial unique index
-- only constrains 'generating' rows; completed/failed/superseded plans are
-- unaffected, so a user can still accumulate history.
CREATE UNIQUE INDEX IF NOT EXISTS fitness_plans_one_generating_per_user
    ON fitness_plans (user_id) WHERE status = 'generating';

-- +goose Down
DROP INDEX IF EXISTS fitness_plans_one_generating_per_user;
ALTER TABLE fitness_plans DROP COLUMN IF EXISTS error;
