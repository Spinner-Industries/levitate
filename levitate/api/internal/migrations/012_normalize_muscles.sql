-- +goose Up

CREATE TABLE muscles (
    id   UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    name TEXT NOT NULL UNIQUE
);

CREATE TABLE movement_muscles (
    movement_id UUID NOT NULL REFERENCES movements(id) ON DELETE CASCADE,
    muscle_id   UUID NOT NULL REFERENCES muscles(id)  ON DELETE CASCADE,
    PRIMARY KEY (movement_id, muscle_id)
);

CREATE INDEX movement_muscles_movement_id_idx ON movement_muscles(movement_id);

-- Migrate existing muscle_targeted arrays into the new tables.
INSERT INTO muscles (name)
SELECT DISTINCT unnest(muscle_targeted)
FROM movements
WHERE array_length(muscle_targeted, 1) > 0
ON CONFLICT (name) DO NOTHING;

INSERT INTO movement_muscles (movement_id, muscle_id)
SELECT m.id, mu.id
FROM movements m
JOIN LATERAL unnest(m.muscle_targeted) AS t(name) ON true
JOIN muscles mu ON mu.name = t.name;

ALTER TABLE movements DROP COLUMN muscle_targeted;

-- +goose Down

ALTER TABLE movements ADD COLUMN muscle_targeted TEXT[] NOT NULL DEFAULT '{}';

UPDATE movements mv
SET muscle_targeted = COALESCE((
    SELECT ARRAY_AGG(mu.name)
    FROM movement_muscles mm
    JOIN muscles mu ON mu.id = mm.muscle_id
    WHERE mm.movement_id = mv.id
), '{}');

DROP TABLE movement_muscles;
DROP TABLE muscles;
