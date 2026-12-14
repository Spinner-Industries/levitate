-- +goose Up
ALTER TABLE set_logs
    ADD COLUMN band_brand TEXT,
    ADD COLUMN band_color TEXT;

-- +goose Down
ALTER TABLE set_logs
    DROP COLUMN band_brand,
    DROP COLUMN band_color;
