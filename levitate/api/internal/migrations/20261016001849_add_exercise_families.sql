-- +goose Up
-- ADR 040: an exercise family is the exercise ("Deadlift"); each exercises row
-- is one equipment version of it. A family slot lets the trainee pick the
-- equipment at workout time.
CREATE TABLE IF NOT EXISTS exercise_families (
  id             UUID PRIMARY KEY DEFAULT gen_random_uuid(),
  name           TEXT NOT NULL,
  movement_id    UUID REFERENCES movements(id) ON DELETE SET NULL,
  notes          TEXT,
  instructions   TEXT,
  is_custom      BOOLEAN NOT NULL DEFAULT false,
  catalog_status TEXT NOT NULL DEFAULT 'approved'
                 CHECK (catalog_status IN ('private','pending','approved','rejected')),
  created_by     UUID REFERENCES users(id) ON DELETE SET NULL,
  created_at     TIMESTAMPTZ NOT NULL DEFAULT now(),
  updated_at     TIMESTAMPTZ NOT NULL DEFAULT now(),
  deleted_at     TIMESTAMPTZ
);
CREATE UNIQUE INDEX IF NOT EXISTS exercise_families_catalog_unique
  ON exercise_families (LOWER(name), movement_id) NULLS NOT DISTINCT
  WHERE is_custom = false AND deleted_at IS NULL;
CREATE INDEX IF NOT EXISTS exercise_families_movement_id_idx ON exercise_families(movement_id);

ALTER TABLE exercises
  ADD COLUMN IF NOT EXISTS family_id UUID REFERENCES exercise_families(id) ON DELETE SET NULL;
CREATE INDEX IF NOT EXISTS exercises_family_id_idx ON exercises(family_id);

ALTER TABLE workout_exercises
  ADD COLUMN IF NOT EXISTS family_id UUID REFERENCES exercise_families(id) ON DELETE SET NULL;
ALTER TABLE workout_exercises DROP CONSTRAINT IF EXISTS workout_exercises_slot_kind_check;
ALTER TABLE workout_exercises ADD CONSTRAINT workout_exercises_slot_kind_check
  CHECK (slot_kind IN ('exercise', 'movement', 'family'));

-- Backfill. Every statement only touches exercises without a family, so a
-- re-run is a no-op.

-- 1. One catalog family per name and movement among catalog exercises, named
--    by the name's most common casing. Soft-deleted rows count too, so a
--    restored exercise still has its family.
INSERT INTO exercise_families (name, movement_id, is_custom, catalog_status, created_by, created_at)
SELECT mode() WITHIN GROUP (ORDER BY TRIM(name)),
       movement_id,
       false,
       CASE WHEN bool_or(catalog_status = 'approved') THEN 'approved'
            ELSE (array_agg(catalog_status ORDER BY created_at, id))[1] END,
       (array_agg(created_by ORDER BY created_at, id))[1],
       min(created_at)
FROM exercises
WHERE is_custom = false AND family_id IS NULL
GROUP BY LOWER(TRIM(name)), movement_id
ON CONFLICT DO NOTHING;

-- 2. Catalog exercises join their family, and so does a private exercise named
--    like a catalog one: it is the user's own equipment version of it.
UPDATE exercises e
SET family_id = f.id
FROM exercise_families f
WHERE e.family_id IS NULL
  AND f.is_custom = false AND f.deleted_at IS NULL
  AND LOWER(f.name) = LOWER(TRIM(e.name))
  AND f.movement_id IS NOT DISTINCT FROM e.movement_id;

-- 3. Every other private exercise gets a private family, shared by the same
--    user's versions of it.
INSERT INTO exercise_families (name, movement_id, is_custom, catalog_status, created_by, created_at)
SELECT mode() WITHIN GROUP (ORDER BY TRIM(e.name)), e.movement_id, true, 'private', e.created_by, min(e.created_at)
FROM exercises e
WHERE e.family_id IS NULL
  AND NOT EXISTS (
    SELECT 1 FROM exercise_families f
    WHERE f.is_custom = true AND f.deleted_at IS NULL
      AND f.created_by IS NOT DISTINCT FROM e.created_by
      AND LOWER(f.name) = LOWER(TRIM(e.name))
      AND f.movement_id IS NOT DISTINCT FROM e.movement_id)
GROUP BY e.created_by, LOWER(TRIM(e.name)), e.movement_id;

UPDATE exercises e
SET family_id = f.id
FROM exercise_families f
WHERE e.family_id IS NULL
  AND f.is_custom = true AND f.deleted_at IS NULL
  AND f.created_by IS NOT DISTINCT FROM e.created_by
  AND LOWER(f.name) = LOWER(TRIM(e.name))
  AND f.movement_id IS NOT DISTINCT FROM e.movement_id;

-- +goose Down
UPDATE workout_exercises SET slot_kind = 'exercise' WHERE slot_kind = 'family';
ALTER TABLE workout_exercises DROP CONSTRAINT IF EXISTS workout_exercises_slot_kind_check;
ALTER TABLE workout_exercises ADD CONSTRAINT workout_exercises_slot_kind_check
  CHECK (slot_kind IN ('exercise', 'movement'));
ALTER TABLE workout_exercises DROP COLUMN IF EXISTS family_id;
DROP INDEX IF EXISTS exercises_family_id_idx;
ALTER TABLE exercises DROP COLUMN IF EXISTS family_id;
DROP TABLE IF EXISTS exercise_families;
