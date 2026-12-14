-- +goose Up
-- Enforce unique exercise names within each space (case-insensitive):
--   • Catalog (is_custom = false): name unique across all catalog exercises
--   • My Exercises (is_custom = true): name unique per user
-- Cross-space duplicates are intentionally allowed (a user can name their
-- custom exercise the same as a catalog exercise).

CREATE UNIQUE INDEX exercises_catalog_name_unique
    ON exercises (LOWER(name))
    WHERE is_custom = false;

CREATE UNIQUE INDEX exercises_user_name_unique
    ON exercises (LOWER(name), created_by)
    WHERE is_custom = true;

-- +goose Down
DROP INDEX IF EXISTS exercises_catalog_name_unique;
DROP INDEX IF EXISTS exercises_user_name_unique;
