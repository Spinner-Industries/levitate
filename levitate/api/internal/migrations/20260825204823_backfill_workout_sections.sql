-- +goose Up
INSERT INTO workout_sections (workout_id, name, sort_order)
SELECT w.id, defaults.name, defaults.sort_order
FROM workouts w
CROSS JOIN (VALUES
    ('Warmup', 0),
    ('Main', 1),
    ('Cooldown', 2)
) AS defaults(name, sort_order)
ON CONFLICT (workout_id, lower(name)) DO NOTHING;

UPDATE workout_exercises we
SET section_id = sections.id
FROM workout_sections sections
WHERE sections.workout_id = we.workout_id
  AND lower(sections.name) = lower(we.section)
  AND we.section_id IS DISTINCT FROM sections.id;

UPDATE workout_supersets ws
SET section_id = sections.id
FROM workout_sections sections
WHERE sections.workout_id = ws.workout_id
  AND lower(sections.name) = lower(ws.section)
  AND ws.section_id IS DISTINCT FROM sections.id;

-- +goose Down
SELECT 1;
