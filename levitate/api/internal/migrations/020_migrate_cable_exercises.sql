-- +goose Up
UPDATE exercises
SET resistance_type = 'weight',
    weight_type     = 'cable_pulley'
WHERE resistance_type = 'cable';

-- +goose Down
UPDATE exercises
SET resistance_type = 'cable',
    weight_type     = NULL
WHERE weight_type = 'cable_pulley';
