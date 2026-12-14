-- +goose Up
-- ADR 068: the alias pass records each exercise family it asked, so it asks
-- again only after reReviewAfterDays. The review queue joins on entity_type,
-- so family rows never enter it.
ALTER TABLE catalog_reviews DROP CONSTRAINT IF EXISTS catalog_reviews_entity_type_check;
ALTER TABLE catalog_reviews ADD CONSTRAINT catalog_reviews_entity_type_check
    CHECK (entity_type IN ('movement', 'exercise', 'workout', 'family'));

-- +goose Down
DELETE FROM catalog_reviews WHERE entity_type = 'family';
ALTER TABLE catalog_reviews DROP CONSTRAINT IF EXISTS catalog_reviews_entity_type_check;
ALTER TABLE catalog_reviews ADD CONSTRAINT catalog_reviews_entity_type_check
    CHECK (entity_type IN ('movement', 'exercise', 'workout'));
