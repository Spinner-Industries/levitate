-- +goose Up
ALTER TABLE exercises
    ADD COLUMN band_type_id UUID REFERENCES band_types(id) ON DELETE SET NULL;

-- +goose Down
ALTER TABLE exercises DROP COLUMN band_type_id;
