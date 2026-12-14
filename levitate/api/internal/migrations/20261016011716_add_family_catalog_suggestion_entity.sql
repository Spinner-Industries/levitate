-- +goose Up
-- ADR 041: catalog-cleaner relinks exercise families onto movement patterns
-- with family modify suggestions.
ALTER TABLE catalog_suggestions DROP CONSTRAINT IF EXISTS catalog_suggestions_entity_type_check;
ALTER TABLE catalog_suggestions ADD CONSTRAINT catalog_suggestions_entity_type_check
    CHECK (entity_type IN ('movement', 'exercise', 'workout', 'family'));

-- +goose Down
DELETE FROM catalog_suggestions WHERE entity_type = 'family';
ALTER TABLE catalog_suggestions DROP CONSTRAINT IF EXISTS catalog_suggestions_entity_type_check;
ALTER TABLE catalog_suggestions ADD CONSTRAINT catalog_suggestions_entity_type_check
    CHECK (entity_type IN ('movement', 'exercise', 'workout'));
