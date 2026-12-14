-- +goose Up
CREATE TABLE IF NOT EXISTS catalog_suggestions (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    entity_type TEXT CHECK (entity_type IN ('movement', 'exercise', 'workout')),
    operation TEXT CHECK (operation IN ('add', 'modify', 'delete', 'merge', 'approve')),
    entity_id UUID,
    related_entity_id UUID,
    payload JSONB,
    rationale TEXT NOT NULL,
    confidence TEXT CHECK (confidence IN ('mechanical', 'judgment')),
    status TEXT NOT NULL DEFAULT 'pending' CHECK (status IN ('pending', 'approved', 'rejected')),
    created_by UUID,
    created_at TIMESTAMPTZ DEFAULT now(),
    reviewed_by UUID,
    reviewed_at TIMESTAMPTZ,
    review_note TEXT
);

CREATE INDEX IF NOT EXISTS catalog_suggestions_entity_status_idx
    ON catalog_suggestions (entity_type, entity_id, status);

CREATE INDEX IF NOT EXISTS catalog_suggestions_status_idx
    ON catalog_suggestions (status);

ALTER TABLE catalog_suggestions OWNER TO app_migrate;
GRANT SELECT, INSERT, UPDATE, DELETE ON TABLE catalog_suggestions TO app_rw;

-- +goose Down
DROP TABLE IF EXISTS catalog_suggestions;
