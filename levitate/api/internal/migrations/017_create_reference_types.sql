-- +goose Up
CREATE TABLE resistance_types (
    id         UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    name       TEXT NOT NULL UNIQUE,
    label      TEXT NOT NULL,
    sort_order INT  NOT NULL DEFAULT 0,
    is_active  BOOL NOT NULL DEFAULT TRUE
);

INSERT INTO resistance_types (name, label, sort_order) VALUES
    ('weight',     'Weight',     1),
    ('machine',    'Machine',    2),
    ('band',       'Band',       3),
    ('bodyweight', 'Bodyweight', 4);

CREATE TABLE weight_types (
    id         UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    name       TEXT NOT NULL UNIQUE,
    label      TEXT NOT NULL,
    sort_order INT  NOT NULL DEFAULT 0,
    is_active  BOOL NOT NULL DEFAULT TRUE
);

INSERT INTO weight_types (name, label, sort_order) VALUES
    ('barbell',      'Barbell',      1),
    ('dumbbell',     'Dumbbell',     2),
    ('kettlebell',   'Kettlebell',   3),
    ('landmine',     'Landmine',     4),
    ('ez_bar',       'EZ Bar',       5),
    ('cable_pulley', 'Cable Pulley', 6),
    ('trap_bar',     'Trap Bar',     7);

-- +goose Down
DROP TABLE IF EXISTS weight_types;
DROP TABLE IF EXISTS resistance_types;
