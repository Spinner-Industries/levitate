-- +goose Up
-- Append-only operational metadata for permanent catalog deletions. This table
-- deliberately has no foreign keys or authored catalog content so its rows
-- survive deletion of both the source entity and any later archive purge.
CREATE TABLE IF NOT EXISTS catalog_deletions (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    entity_type TEXT NOT NULL CHECK (entity_type IN ('exercise', 'movement', 'workout')),
    entity_id UUID NOT NULL,
    deleted_by UUID NOT NULL,
    deleted_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    dependent_row_counts JSONB NOT NULL DEFAULT '{}'::jsonb
        CHECK (jsonb_typeof(dependent_row_counts) = 'object'),
    deletion_operation_id UUID NOT NULL
);

CREATE INDEX IF NOT EXISTS catalog_deletions_operation_idx
    ON catalog_deletions (deletion_operation_id);

-- +goose Down
DROP TABLE IF EXISTS catalog_deletions;
