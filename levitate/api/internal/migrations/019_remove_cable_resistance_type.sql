-- +goose Up
DELETE FROM resistance_types WHERE name = 'cable';

-- +goose Down
INSERT INTO resistance_types (name, label, sort_order)
VALUES ('cable', 'Cable', 5)
ON CONFLICT (name) DO NOTHING;
