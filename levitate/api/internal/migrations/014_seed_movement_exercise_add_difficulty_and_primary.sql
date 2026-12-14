-- +goose Up
-- ADR 069 / #3199: this migration's rows (catalog, program, pose or account
-- data) are not part of the public tree. Its version and every schema
-- statement are unchanged; a fresh database gets the small test set in
-- internal/testset instead.

-- ─────────────────────────────────────────────────────────────────────────────
-- SCHEMA UPDATES
-- ─────────────────────────────────────────────────────────────────────────────
ALTER TABLE movement_muscles
ADD COLUMN IF NOT EXISTS is_primary BOOLEAN NOT NULL DEFAULT true;

ALTER TABLE exercises
ADD COLUMN IF NOT EXISTS difficulty TEXT NOT NULL DEFAULT 'intermediate'
CHECK (difficulty IN ('beginner','intermediate','advanced'));

-- +goose Down
ALTER TABLE exercises DROP COLUMN IF EXISTS difficulty;

ALTER TABLE movement_muscles DROP COLUMN IF EXISTS is_primary;
