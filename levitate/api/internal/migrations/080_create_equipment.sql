-- +goose Up

-- Bodyweight equipment catalog (TRX, rings, etc.). A simple seeded reference
-- list, selectable as an optional Equipment on bodyweight exercises.
CREATE TABLE IF NOT EXISTS equipment (
    id         UUID        PRIMARY KEY DEFAULT gen_random_uuid(),
    name       TEXT        NOT NULL UNIQUE,
    sort_order INT         NOT NULL DEFAULT 0,
    is_active  BOOLEAN     NOT NULL DEFAULT TRUE,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now()
);

INSERT INTO equipment (name, sort_order) VALUES
    ('TRX',             10),
    ('Gymnastic Rings', 20),
    ('Pull-up Bar',     30),
    ('Dip Bars',        40),
    ('Parallettes',     50),
    ('Ab Wheel',        60),
    ('Plyo Box',        70),
    ('Jump Rope',       80)
ON CONFLICT (name) DO NOTHING;

ALTER TABLE exercises
    ADD COLUMN IF NOT EXISTS equipment_id UUID REFERENCES equipment(id) ON DELETE SET NULL;

-- +goose Down

ALTER TABLE exercises DROP COLUMN IF EXISTS equipment_id;
DROP TABLE IF EXISTS equipment;
