-- +goose Up
-- #3261: the catalog cleaner's figure pass records each figure it judges as a
-- movement_figure or family_figure review, apart from the movement and family
-- reviews the review queue and the alias pass read, with its verdict as the
-- outcome. A family renamed or moved loses its figure reviews, so it is due again.
ALTER TABLE catalog_reviews DROP CONSTRAINT IF EXISTS catalog_reviews_entity_type_check;
ALTER TABLE catalog_reviews ADD CONSTRAINT catalog_reviews_entity_type_check
    CHECK (entity_type IN ('movement', 'exercise', 'workout', 'family', 'movement_figure', 'family_figure'));
ALTER TABLE catalog_reviews DROP CONSTRAINT IF EXISTS catalog_reviews_outcome_check;
ALTER TABLE catalog_reviews ADD CONSTRAINT catalog_reviews_outcome_check
    CHECK (outcome IN ('no_change', 'suggested', 'dry_run', 'fits', 'no_figure', 'needs_drawing'));

-- +goose Down
DELETE FROM catalog_reviews WHERE entity_type IN ('movement_figure', 'family_figure');
ALTER TABLE catalog_reviews DROP CONSTRAINT IF EXISTS catalog_reviews_outcome_check;
ALTER TABLE catalog_reviews ADD CONSTRAINT catalog_reviews_outcome_check
    CHECK (outcome IN ('no_change', 'suggested', 'dry_run'));
ALTER TABLE catalog_reviews DROP CONSTRAINT IF EXISTS catalog_reviews_entity_type_check;
ALTER TABLE catalog_reviews ADD CONSTRAINT catalog_reviews_entity_type_check
    CHECK (entity_type IN ('movement', 'exercise', 'workout', 'family'));
