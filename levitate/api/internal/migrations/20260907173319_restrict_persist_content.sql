-- +goose Up
-- ADR 069 / #3199: this migration's rows (catalog, program, pose or account
-- data) are not part of the public tree. Its version and every schema
-- statement are unchanged; a fresh database gets the small test set in
-- internal/testset instead.

CREATE TABLE IF NOT EXISTS content_access_restrictions (
    content_type TEXT NOT NULL CHECK (content_type IN ('workout', 'progression')),
    root_id UUID NOT NULL,
    owner_user_id UUID NOT NULL,
    provenance TEXT NOT NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    PRIMARY KEY (content_type, root_id)
);

CREATE INDEX IF NOT EXISTS content_access_restrictions_owner_idx
    ON content_access_restrictions (owner_user_id, content_type);

-- Dry-run inventory and rollback record. Other-user references are retained.
CREATE TABLE IF NOT EXISTS persist_remediation_manifest (
    entity_type TEXT NOT NULL,
    entity_id UUID NOT NULL,
    owner_user_id UUID NOT NULL,
    details JSONB NOT NULL,
    captured_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    PRIMARY KEY (entity_type, entity_id)
);

-- +goose Down
DROP TABLE IF EXISTS content_access_restrictions;

DROP TABLE IF EXISTS persist_remediation_manifest;
