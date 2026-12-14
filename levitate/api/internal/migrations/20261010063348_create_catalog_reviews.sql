-- +goose Up
CREATE TABLE IF NOT EXISTS catalog_reviews (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    entity_type TEXT NOT NULL CHECK (entity_type IN ('movement', 'exercise', 'workout')),
    entity_id UUID NOT NULL,
    reviewed_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    model TEXT NOT NULL,
    outcome TEXT NOT NULL CHECK (outcome IN ('no_change', 'suggested', 'dry_run')),
    suggestion_id UUID REFERENCES catalog_suggestions (id) ON DELETE SET NULL
);

CREATE INDEX IF NOT EXISTS catalog_reviews_entity_reviewed_idx
    ON catalog_reviews (entity_type, entity_id, reviewed_at DESC);

ALTER TABLE catalog_reviews OWNER TO app_migrate;
GRANT SELECT, INSERT, UPDATE, DELETE ON TABLE catalog_reviews TO app_rw;

-- +goose Down
DROP TABLE IF EXISTS catalog_reviews;
