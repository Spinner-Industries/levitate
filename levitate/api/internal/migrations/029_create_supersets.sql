-- +goose Up
CREATE TABLE workout_supersets (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    workout_id UUID NOT NULL REFERENCES workouts(id) ON DELETE CASCADE,
    name TEXT NOT NULL DEFAULT '',
    section TEXT NOT NULL DEFAULT 'main' CHECK (section IN ('warmup','main','cooldown')),
    sort_order INT NOT NULL DEFAULT 0,
    created_at TIMESTAMPTZ DEFAULT now(),
    updated_at TIMESTAMPTZ DEFAULT now()
);
CREATE INDEX workout_supersets_workout_id_idx ON workout_supersets(workout_id);

ALTER TABLE workout_exercises
    ADD COLUMN superset_id UUID REFERENCES workout_supersets(id) ON DELETE SET NULL;

-- +goose Down
ALTER TABLE workout_exercises DROP COLUMN superset_id;
DROP TABLE workout_supersets;
