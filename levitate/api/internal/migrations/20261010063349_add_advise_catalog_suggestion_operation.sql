-- +goose Up
ALTER TABLE catalog_suggestions DROP CONSTRAINT IF EXISTS catalog_suggestions_operation_check;
ALTER TABLE catalog_suggestions ADD CONSTRAINT catalog_suggestions_operation_check
    CHECK (operation IN ('add', 'modify', 'delete', 'merge', 'approve', 'advise'));

-- +goose Down
DELETE FROM catalog_suggestions WHERE operation = 'advise';
ALTER TABLE catalog_suggestions DROP CONSTRAINT IF EXISTS catalog_suggestions_operation_check;
ALTER TABLE catalog_suggestions ADD CONSTRAINT catalog_suggestions_operation_check
    CHECK (operation IN ('add', 'modify', 'delete', 'merge', 'approve'));
