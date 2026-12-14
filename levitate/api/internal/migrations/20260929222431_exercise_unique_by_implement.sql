-- +goose Up
-- Exercise names no longer carry the implement: "Row" with dumbbells and "Row"
-- with a barbell are different exercises, told apart by resistance_type and
-- weight_type (docs/catalog-standards.md, rules N2/N10/A4). Uniqueness moves from
-- the name alone to name + implement. The index names are unchanged because
-- isDuplicateNameErr matches on them. Soft-deleted rows no longer block a name.
DROP INDEX IF EXISTS exercises_catalog_name_unique;
DROP INDEX IF EXISTS exercises_user_name_unique;

CREATE UNIQUE INDEX IF NOT EXISTS exercises_catalog_name_unique
    ON exercises (LOWER(name), COALESCE(resistance_type, ''), COALESCE(weight_type, ''))
    WHERE is_custom = false AND deleted_at IS NULL;

CREATE UNIQUE INDEX IF NOT EXISTS exercises_user_name_unique
    ON exercises (LOWER(name), created_by, COALESCE(resistance_type, ''), COALESCE(weight_type, ''))
    WHERE is_custom = true AND deleted_at IS NULL;

-- Retire the older style of putting the implement in resistance_type (rule A4):
-- resistance_type 'dumbbell' becomes resistance_type 'weight' + weight_type 'dumbbell'.
UPDATE exercises
SET weight_type = CASE resistance_type WHEN 'cable' THEN 'cable_pulley' ELSE resistance_type END,
    resistance_type = 'weight'
WHERE resistance_type IN ('barbell', 'dumbbell', 'kettlebell', 'cable');

UPDATE workout_exercises
SET weight_type = CASE resistance_type WHEN 'cable' THEN 'cable_pulley' ELSE resistance_type END,
    resistance_type = 'weight'
WHERE resistance_type IN ('barbell', 'dumbbell', 'kettlebell', 'cable');

-- +goose Down
DROP INDEX IF EXISTS exercises_catalog_name_unique;
DROP INDEX IF EXISTS exercises_user_name_unique;
-- Restoring the name-only indexes would fail once two exercises share a name,
-- so Down leaves uniqueness unenforced rather than half-applied.
