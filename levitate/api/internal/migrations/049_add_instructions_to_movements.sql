-- +goose Up
ALTER TABLE movements
    ADD COLUMN IF NOT EXISTS instructions JSONB;

-- +goose Down
ALTER TABLE movements DROP COLUMN IF EXISTS instructions;
