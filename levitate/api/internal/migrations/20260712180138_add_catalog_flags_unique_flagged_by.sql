-- +goose Up
CREATE UNIQUE INDEX IF NOT EXISTS catalog_flags_unique_flagged_by
    ON catalog_flags (item_type, item_id, flagged_by);

-- +goose Down
DROP INDEX IF EXISTS catalog_flags_unique_flagged_by;
