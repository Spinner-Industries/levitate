-- +goose Up
CREATE TABLE sports (
    id         UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    name       TEXT NOT NULL UNIQUE,
    label      TEXT NOT NULL,
    sort_order INT  NOT NULL DEFAULT 0,
    is_active  BOOL NOT NULL DEFAULT TRUE
);

INSERT INTO sports (name, label, sort_order) VALUES
    ('cycling',      'Cycling',        1),
    ('running',      'Running',        2),
    ('swimming',     'Swimming',       3),
    ('climbing',     'Climbing',       4),
    ('rowing',       'Rowing',         5),
    ('triathlon',    'Triathlon',      6),
    ('powerlifting', 'Powerlifting',   7),
    ('weightlifting','Weightlifting',  8),
    ('crossfit',     'CrossFit',       9),
    ('yoga',         'Yoga',           10),
    ('pilates',      'Pilates',        11),
    ('martial_arts', 'Martial Arts',   12),
    ('football',     'Football',       13),
    ('basketball',   'Basketball',     14),
    ('soccer',       'Soccer',         15),
    ('tennis',       'Tennis',         16),
    ('golf',         'Golf',           17),
    ('skiing',       'Skiing',         18),
    ('snowboarding', 'Snowboarding',   19),
    ('surfing',      'Surfing',        20);

ALTER TABLE workouts
    ADD COLUMN sport_id   UUID REFERENCES sports(id) ON DELETE SET NULL,
    ADD COLUMN sport_name TEXT;

-- +goose Down
ALTER TABLE workouts DROP COLUMN sport_name;
ALTER TABLE workouts DROP COLUMN sport_id;
DROP TABLE sports;
