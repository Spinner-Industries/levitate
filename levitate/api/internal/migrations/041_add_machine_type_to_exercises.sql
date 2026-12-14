-- +goose Up
ALTER TABLE exercises
    ADD COLUMN IF NOT EXISTS machine_type_id UUID REFERENCES machine_types(id) ON DELETE SET NULL;

-- +goose Down
ALTER TABLE exercises DROP COLUMN machine_type_id;
