-- +goose Up
-- A family slot ("Stationary Bike — any equipment") is sets and reps, but the
-- add flow made one for any exercise, so a timed or distance exercise added at
-- the Exercise level asked for reps. The app now adds the exercise itself;
-- this turns the slots already saved into it, with the catalog's duration or
-- distance. Once applied no row matches, so a re-run changes nothing.
WITH picked AS (
  SELECT we.id AS slot_id, x.*
  FROM workout_exercises we
  JOIN workouts w ON w.id = we.workout_id
  JOIN LATERAL (
    -- The slot's default, else the catalog's version, else the author's own.
    SELECT e.name, e.exercise_type, e.suggested_sets, e.suggested_duration, e.suggested_distance,
           e.distance_unit, e.resistance_type, e.weight_type, e.laterality
    FROM exercises e
    WHERE e.family_id = we.family_id AND e.deleted_at IS NULL
      AND (e.catalog_status = 'approved' OR (e.is_custom AND e.created_by = w.created_by))
    ORDER BY (e.id = we.default_exercise_id) DESC, e.is_custom, e.created_at, e.id
    LIMIT 1
  ) x ON true
  WHERE we.slot_kind = 'family' AND we.exercise_type = 'set'
    AND NOT EXISTS (
      SELECT 1 FROM exercises s
      WHERE s.family_id = we.family_id AND s.deleted_at IS NULL AND s.exercise_type = 'set')
), converted AS (
  UPDATE workout_exercises we
  SET slot_kind = 'exercise', family_id = NULL, default_exercise_id = NULL,
      exercise_name = p.name, exercise_type = p.exercise_type,
      suggested_sets = p.suggested_sets, suggested_reps = NULL,
      suggested_duration = p.suggested_duration,
      suggested_distance = p.suggested_distance, distance_unit = p.distance_unit,
      resistance_type = p.resistance_type, weight_type = p.weight_type,
      laterality = p.laterality, is_bilateral = (p.laterality = 'bilateral'),
      updated_at = now()
  FROM picked p
  WHERE we.id = p.slot_id
  RETURNING we.id
), unhidden AS (
  DELETE FROM workout_exercise_exclusions
  WHERE workout_exercise_id IN (SELECT id FROM converted)
)
-- The slot's reps rows; their per-equipment loads go with them.
DELETE FROM workout_exercise_sets
WHERE workout_exercise_id IN (SELECT id FROM converted);

-- +goose Down
-- Nothing to undo: the slots' reps were never what these exercises take.
SELECT 1;
