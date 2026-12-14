-- +goose Up
-- #1507: a public catalog workout must not show an empty section heading.
-- Every workout was given Warmup / Main / Cooldown by the section backfill, so
-- a catalog workout that only fills one of them (the Rotator Cuff Warm-Up
-- template has warmup exercises only, and no owner who could delete the other
-- two through the API) shows the rest as bare headings in the Marketplace.
-- Drop the empty sections of approved professional workouts. Personal
-- workouts keep theirs: an empty section there is a place to add exercises.
-- A section is empty when it holds neither an exercise nor a superset, the
-- same test DeleteSection applies. Re-running deletes nothing new.
DELETE FROM workout_sections s
USING workouts w
WHERE w.id = s.workout_id
  AND w.workout_type = 'professional'
  AND w.catalog_status = 'approved'
  AND NOT EXISTS (SELECT 1 FROM workout_exercises we WHERE we.workout_id = s.workout_id AND we.section_id = s.id)
  AND NOT EXISTS (SELECT 1 FROM workout_supersets ws WHERE ws.workout_id = s.workout_id AND ws.section_id = s.id);

-- +goose Down
SELECT 1;
