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

-- +goose StatementBegin
DO $$
BEGIN
    IF EXISTS (SELECT 1 FROM workout_exercises WHERE section_id IS NULL)
       OR EXISTS (SELECT 1 FROM workout_supersets WHERE section_id IS NULL) THEN
        RAISE EXCEPTION 'section assignments remain null after backfill';
    END IF;
END;
$$;
-- +goose StatementEnd

ALTER TABLE workout_exercises
    ALTER COLUMN section_id SET NOT NULL;
ALTER TABLE workout_supersets
    ALTER COLUMN section_id SET NOT NULL;

-- +goose StatementBegin
DO $$
BEGIN
    IF NOT EXISTS (
        SELECT 1 FROM pg_constraint
        WHERE conname = 'workout_exercises_workout_section_fkey'
          AND conrelid = 'workout_exercises'::regclass
    ) THEN
        ALTER TABLE workout_exercises
            ADD CONSTRAINT workout_exercises_workout_section_fkey
            FOREIGN KEY (workout_id, section_id)
            REFERENCES workout_sections(workout_id, id);
    END IF;

    IF NOT EXISTS (
        SELECT 1 FROM pg_constraint
        WHERE conname = 'workout_supersets_workout_section_fkey'
          AND conrelid = 'workout_supersets'::regclass
    ) THEN
        ALTER TABLE workout_supersets
            ADD CONSTRAINT workout_supersets_workout_section_fkey
            FOREIGN KEY (workout_id, section_id)
            REFERENCES workout_sections(workout_id, id);
    END IF;
END;
$$;
-- +goose StatementEnd

-- +goose Down
ALTER TABLE workout_exercises
    DROP CONSTRAINT IF EXISTS workout_exercises_workout_section_fkey;
ALTER TABLE workout_supersets
    DROP CONSTRAINT IF EXISTS workout_supersets_workout_section_fkey;

ALTER TABLE workout_exercises
    ALTER COLUMN section_id DROP NOT NULL;
ALTER TABLE workout_supersets
    ALTER COLUMN section_id DROP NOT NULL;
