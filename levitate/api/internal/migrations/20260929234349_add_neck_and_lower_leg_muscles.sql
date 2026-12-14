-- +goose Up
-- Muscles the movement catalog needs but the seed never had: the ankle evertors
-- and tibialis posterior (Ankle Eversion / Inversion), the deep neck flexors and
-- other neck muscles (Cervical Retraction / Isometric, Stretch (Neck)), and
-- supraspinatus (Shoulder Abduction). Movement links are catalog data and were
-- set in production directly; this keeps every environment's muscle list in step.
INSERT INTO muscles (name, muscle_group) VALUES
    ('Fibularis Longus', 'Lower Legs'),
    ('Fibularis Brevis', 'Lower Legs'),
    ('Tibialis Posterior', 'Lower Legs'),
    ('Longus Colli', 'Neck'),
    ('Longus Capitis', 'Neck'),
    ('Sternocleidomastoid', 'Neck'),
    ('Levator Scapulae', 'Neck'),
    ('Supraspinatus', 'Shoulders')
ON CONFLICT (name) DO NOTHING;

-- +goose Down
DELETE FROM muscles WHERE name IN (
    'Fibularis Longus', 'Fibularis Brevis', 'Tibialis Posterior', 'Longus Colli',
    'Longus Capitis', 'Sternocleidomastoid', 'Levator Scapulae', 'Supraspinatus'
);
