-- +goose Up
INSERT INTO weight_types (name, label, sort_order)
VALUES ('plate', 'Plate', 8)
ON CONFLICT (name) DO NOTHING;

-- +goose Down
DELETE FROM weight_types WHERE name = 'plate';
