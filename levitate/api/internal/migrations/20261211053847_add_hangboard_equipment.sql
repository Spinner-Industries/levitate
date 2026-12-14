-- +goose Up

-- Hangboard joins the bodyweight equipment list (080), between Pull-up Bar
-- and Dip Bars, so a finger hang can name the board it is done on.
INSERT INTO equipment (name, sort_order) VALUES
    ('Hangboard', 35)
ON CONFLICT (name) DO NOTHING;

-- +goose Down

-- exercises.equipment_id is ON DELETE SET NULL, so exercises keep their rows.
DELETE FROM equipment WHERE name = 'Hangboard';
