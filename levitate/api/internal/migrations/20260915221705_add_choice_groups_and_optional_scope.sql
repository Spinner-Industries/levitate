-- +goose Up
ALTER TABLE workout_supersets
    ADD COLUMN IF NOT EXISTS group_kind TEXT NOT NULL DEFAULT 'superset';

ALTER TABLE workout_supersets
    DROP CONSTRAINT IF EXISTS workout_supersets_group_kind_check;
ALTER TABLE workout_supersets
    ADD CONSTRAINT workout_supersets_group_kind_check
    CHECK (group_kind IN ('superset', 'choice'));

ALTER TABLE workout_exercises
    ADD COLUMN IF NOT EXISTS is_optional BOOLEAN NOT NULL DEFAULT false;

ALTER TABLE workout_sections
    ADD COLUMN IF NOT EXISTS is_optional BOOLEAN NOT NULL DEFAULT false;

-- +goose Down
ALTER TABLE workout_sections DROP COLUMN IF EXISTS is_optional;
ALTER TABLE workout_exercises DROP COLUMN IF EXISTS is_optional;
ALTER TABLE workout_supersets DROP CONSTRAINT IF EXISTS workout_supersets_group_kind_check;
ALTER TABLE workout_supersets DROP COLUMN IF EXISTS group_kind;
