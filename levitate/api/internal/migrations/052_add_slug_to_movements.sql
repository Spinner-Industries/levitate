-- +goose Up
ALTER TABLE movements ADD COLUMN IF NOT EXISTS slug TEXT;

-- Backfill: convert movement name to a URL-safe slug.
-- Lowercases the name, collapses any run of non-alphanumeric characters to a
-- single hyphen, then strips leading/trailing hyphens.  Duplicate base slugs
-- (same cleaned name, different rows) get a numeric suffix (-2, -3, …) ordered
-- by created_at so the oldest row keeps the plain slug.
WITH slugged AS (
    SELECT id,
           ROW_NUMBER() OVER (
               PARTITION BY regexp_replace(
                   regexp_replace(lower(trim(name)), '[^a-z0-9]+', '-', 'g'),
                   '^-|-$', '', 'g'
               )
               ORDER BY created_at, id
           ) AS rn,
           regexp_replace(
               regexp_replace(lower(trim(name)), '[^a-z0-9]+', '-', 'g'),
               '^-|-$', '', 'g'
           ) AS base_slug
    FROM movements
)
UPDATE movements m
SET slug = CASE
    WHEN s.rn = 1 THEN s.base_slug
    ELSE s.base_slug || '-' || s.rn
END
FROM slugged s
WHERE m.id = s.id;

CREATE UNIQUE INDEX IF NOT EXISTS movements_slug_idx ON movements (slug) WHERE slug IS NOT NULL;

-- +goose Down
DROP INDEX IF EXISTS movements_slug_idx;
ALTER TABLE movements DROP COLUMN IF EXISTS slug;
