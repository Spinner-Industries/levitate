-- +goose Up
-- Re-backfill exercise_name for rows where it still equals movement_name
-- (i.e. rows that got a naive backfill before the catalog-join logic existed).
UPDATE workout_exercises we
SET exercise_name = (
    SELECT e.name
    FROM exercises e
    WHERE e.movement_id = we.movement_id
      AND e.exercise_type = we.exercise_type
      AND (e.resistance_type IS NOT DISTINCT FROM we.resistance_type)
      AND (e.weight_type IS NOT DISTINCT FROM we.weight_type)
    LIMIT 1
)
WHERE we.movement_id IS NOT NULL
  AND we.exercise_name = we.movement_name
  AND EXISTS (
      SELECT 1 FROM exercises e
      WHERE e.movement_id = we.movement_id
        AND e.exercise_type = we.exercise_type
        AND (e.resistance_type IS NOT DISTINCT FROM we.resistance_type)
        AND (e.weight_type IS NOT DISTINCT FROM we.weight_type)
  );

-- +goose Down
-- Non-reversible: we cannot recover the original movement_name-as-exercise_name state meaningfully.
SELECT 1;
