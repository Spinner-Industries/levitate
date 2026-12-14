-- +goose Up
ALTER TABLE movements ADD COLUMN photo BYTEA;

-- +goose Down
ALTER TABLE movements DROP COLUMN photo;
