-- +goose Up
ALTER TABLE workout_exercises
    ADD COLUMN IF NOT EXISTS exercise_name TEXT NOT NULL DEFAULT '';

-- Best-effort backfill: match to exercises catalog on movement + type + equipment.
-- Falls back to movement_name when no unique match is found.
UPDATE workout_exercises we
SET exercise_name = COALESCE(
    (
        SELECT e.name
        FROM exercises e
        WHERE e.movement_id = we.movement_id
          AND e.exercise_type = we.exercise_type
          AND (e.resistance_type IS NOT DISTINCT FROM we.resistance_type)
          AND (e.weight_type IS NOT DISTINCT FROM we.weight_type)
        LIMIT 1
    ),
    we.movement_name
)
WHERE we.exercise_name = '';

-- +goose Down
ALTER TABLE workout_exercises DROP COLUMN exercise_name;
