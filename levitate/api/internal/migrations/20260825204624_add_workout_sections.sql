-- +goose Up
CREATE TABLE IF NOT EXISTS workout_sections (
    id          UUID        PRIMARY KEY DEFAULT gen_random_uuid(),
    workout_id  UUID        NOT NULL REFERENCES workouts(id) ON DELETE CASCADE,
    name        TEXT        NOT NULL,
    sort_order  INT         NOT NULL DEFAULT 0,
    created_at  TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at  TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE UNIQUE INDEX IF NOT EXISTS workout_sections_workout_id_name_idx
    ON workout_sections(workout_id, lower(name));
CREATE UNIQUE INDEX IF NOT EXISTS workout_sections_workout_id_id_idx
    ON workout_sections(workout_id, id);
CREATE INDEX IF NOT EXISTS workout_sections_workout_id_idx
    ON workout_sections(workout_id);

ALTER TABLE workout_exercises
    ADD COLUMN IF NOT EXISTS section_id UUID;
ALTER TABLE workout_supersets
    ADD COLUMN IF NOT EXISTS section_id UUID;

ALTER TABLE workout_exercises
    DROP CONSTRAINT IF EXISTS workout_exercises_section_check;
ALTER TABLE workout_supersets
    DROP CONSTRAINT IF EXISTS workout_supersets_section_check;

-- +goose Down
ALTER TABLE workout_exercises
    DROP COLUMN IF EXISTS section_id;
ALTER TABLE workout_supersets
    DROP COLUMN IF EXISTS section_id;

DROP TABLE IF EXISTS workout_sections;
