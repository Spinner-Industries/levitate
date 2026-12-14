-- +goose Up
-- Backfill columns that were missing from tables created before schema was finalised.
ALTER TABLE movement_sources    ADD COLUMN IF NOT EXISTS created_at  TIMESTAMPTZ NOT NULL DEFAULT now();
ALTER TABLE movement_votes      ADD COLUMN IF NOT EXISTS created_at  TIMESTAMPTZ NOT NULL DEFAULT now();
ALTER TABLE movement_votes      ADD COLUMN IF NOT EXISTS updated_at  TIMESTAMPTZ NOT NULL DEFAULT now();
ALTER TABLE movement_relations  ADD COLUMN IF NOT EXISTS created_by  UUID REFERENCES user_profiles(id) ON DELETE CASCADE;
ALTER TABLE movement_relations  ADD COLUMN IF NOT EXISTS created_at  TIMESTAMPTZ NOT NULL DEFAULT now();
ALTER TABLE contributor_reputation ADD COLUMN IF NOT EXISTS updated_at TIMESTAMPTZ NOT NULL DEFAULT now();

-- +goose Down
ALTER TABLE movement_sources       DROP COLUMN IF EXISTS created_at;
ALTER TABLE movement_votes         DROP COLUMN IF EXISTS created_at;
ALTER TABLE movement_votes         DROP COLUMN IF EXISTS updated_at;
ALTER TABLE movement_relations     DROP COLUMN IF EXISTS created_by;
ALTER TABLE movement_relations     DROP COLUMN IF EXISTS created_at;
ALTER TABLE contributor_reputation DROP COLUMN IF EXISTS updated_at;
