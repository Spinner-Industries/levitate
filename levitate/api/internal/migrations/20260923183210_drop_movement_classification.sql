-- +goose Up
ALTER TABLE movements DROP COLUMN IF EXISTS mechanics;
ALTER TABLE movements DROP COLUMN IF EXISTS force_type;
ALTER TABLE deleted_movements DROP COLUMN IF EXISTS mechanics;
ALTER TABLE deleted_movements DROP COLUMN IF EXISTS force_type;

-- +goose Down
ALTER TABLE movements ADD COLUMN IF NOT EXISTS mechanics TEXT;
ALTER TABLE movements ADD COLUMN IF NOT EXISTS force_type TEXT;
ALTER TABLE deleted_movements ADD COLUMN IF NOT EXISTS mechanics TEXT;
ALTER TABLE deleted_movements ADD COLUMN IF NOT EXISTS force_type TEXT;
