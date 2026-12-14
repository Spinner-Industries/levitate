-- +goose Up
-- ADR 068: other names for a catalog exercise family. alias_key is the alias
-- lowercased with everything but letters and digits removed; one key names at
-- most one family.
CREATE TABLE IF NOT EXISTS exercise_family_aliases (
  id         UUID PRIMARY KEY DEFAULT gen_random_uuid(),
  family_id  UUID NOT NULL REFERENCES exercise_families(id) ON DELETE CASCADE,
  alias      TEXT NOT NULL,
  alias_key  TEXT NOT NULL,
  created_by UUID REFERENCES users(id) ON DELETE SET NULL,
  created_at TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE UNIQUE INDEX IF NOT EXISTS exercise_family_aliases_key_unique
  ON exercise_family_aliases (alias_key);
CREATE INDEX IF NOT EXISTS exercise_family_aliases_family_id_idx
  ON exercise_family_aliases (family_id);

-- +goose Down
DROP TABLE IF EXISTS exercise_family_aliases;
