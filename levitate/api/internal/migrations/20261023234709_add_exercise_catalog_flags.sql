-- +goose Up
ALTER TABLE catalog_flags DROP CONSTRAINT IF EXISTS catalog_flags_item_type_check;
ALTER TABLE catalog_flags ADD CONSTRAINT catalog_flags_item_type_check
    CHECK (item_type IN ('movement', 'band_type', 'machine_type', 'exercise'));

-- Nullable: movement, band and machine flags carry a free-text reason only.
ALTER TABLE catalog_flags ADD COLUMN IF NOT EXISTS category TEXT;
ALTER TABLE catalog_flags DROP CONSTRAINT IF EXISTS catalog_flags_category_check;
ALTER TABLE catalog_flags ADD CONSTRAINT catalog_flags_category_check
    CHECK (category IN ('wrong_video', 'wrong_muscles', 'wrong_name', 'wrong_equipment', 'duplicate', 'other'));

ALTER TABLE catalog_flags ALTER COLUMN reason SET DEFAULT '';

-- One open flag per user per item. A resolved flag no longer blocks the same
-- user from reporting the item again.
CREATE UNIQUE INDEX IF NOT EXISTS catalog_flags_unique_open_flagged_by
    ON catalog_flags (item_type, item_id, flagged_by)
    WHERE status = 'open';
DROP INDEX IF EXISTS catalog_flags_unique_flagged_by;

-- +goose Down
DELETE FROM catalog_flags WHERE item_type = 'exercise';
DELETE FROM catalog_flags f
 USING catalog_flags newer
 WHERE f.item_type = newer.item_type
   AND f.item_id = newer.item_id
   AND f.flagged_by = newer.flagged_by
   AND (f.created_at, f.id) < (newer.created_at, newer.id);
CREATE UNIQUE INDEX IF NOT EXISTS catalog_flags_unique_flagged_by
    ON catalog_flags (item_type, item_id, flagged_by);
DROP INDEX IF EXISTS catalog_flags_unique_open_flagged_by;

ALTER TABLE catalog_flags ALTER COLUMN reason DROP DEFAULT;
ALTER TABLE catalog_flags DROP CONSTRAINT IF EXISTS catalog_flags_category_check;
ALTER TABLE catalog_flags DROP COLUMN IF EXISTS category;

ALTER TABLE catalog_flags DROP CONSTRAINT IF EXISTS catalog_flags_item_type_check;
ALTER TABLE catalog_flags ADD CONSTRAINT catalog_flags_item_type_check
    CHECK (item_type IN ('movement', 'band_type', 'machine_type'));
