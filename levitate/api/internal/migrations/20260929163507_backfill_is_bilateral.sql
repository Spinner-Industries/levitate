-- +goose Up
-- is_bilateral = true means both sides work together (a squat); false means the
-- exercise is logged one side at a time, with separate L and R entries (a lunge).
-- The column was added with DEFAULT false and the iOS create paths also sent
-- false, so nearly every exercise was stored as one-sided and asked for L/R reps.
--
-- Backfill: set true everywhere except names that are clearly one-sided. Names
-- ending in Left/Right already are a single side, so they become bilateral too.
-- Every flipped row is recorded in bilateral_backfill_20260929, which is also
-- the run-once guard: if it already has rows, nothing is updated again, so a
-- user who later turns a row back to one-sided is never overridden.

-- Most exercises are bilateral, so that is the default for new rows. Production
-- already has this from main's 20260919000129; the release branch did not.
ALTER TABLE exercises ALTER COLUMN is_bilateral SET DEFAULT true;
ALTER TABLE workout_exercises ALTER COLUMN is_bilateral SET DEFAULT true;

CREATE TABLE IF NOT EXISTS bilateral_backfill_20260929 (
    tbl TEXT NOT NULL,
    id  UUID NOT NULL,
    PRIMARY KEY (tbl, id)
);
ALTER TABLE bilateral_backfill_20260929 OWNER TO app_migrate;

WITH guard AS (
    SELECT NOT EXISTS (SELECT 1 FROM bilateral_backfill_20260929) AS first_run
),
ex AS (
    UPDATE exercises SET is_bilateral = true, updated_at = now()
    WHERE is_bilateral = false
      AND (SELECT first_run FROM guard)
      AND (
          name ~* '\m(left|right)\s*$'
          OR name !~* '(single[- ]?(arm|leg)|one[- ]?(arm|leg)|unilateral|split[- ]stance|split squat|lunge|step[- ]?up|pistol|bulgarian|suitcase carry|side plank|side[- ]?lying|copenhagen|cossack|windmill|iso-lateral|clamshell|curtsy|alternating|bird dog|kickstand|staggered|offset|single leg|one leg)'
      )
    RETURNING id
),
we AS (
    UPDATE workout_exercises SET is_bilateral = true, updated_at = now()
    WHERE is_bilateral = false
      AND (SELECT first_run FROM guard)
      AND (
          COALESCE(NULLIF(exercise_name, ''), movement_name) ~* '\m(left|right)\s*$'
          OR COALESCE(NULLIF(exercise_name, ''), movement_name) !~* '(single[- ]?(arm|leg)|one[- ]?(arm|leg)|unilateral|split[- ]stance|split squat|lunge|step[- ]?up|pistol|bulgarian|suitcase carry|side plank|side[- ]?lying|copenhagen|cossack|windmill|iso-lateral|clamshell|curtsy|alternating|bird dog|kickstand|staggered|offset|single leg|one leg)'
      )
    RETURNING id
)
INSERT INTO bilateral_backfill_20260929 (tbl, id)
SELECT 'exercises', id FROM ex
UNION ALL
SELECT 'workout_exercises', id FROM we
ON CONFLICT DO NOTHING;

-- +goose Down
UPDATE exercises SET is_bilateral = false, updated_at = now()
WHERE id IN (SELECT id FROM bilateral_backfill_20260929 WHERE tbl = 'exercises');

UPDATE workout_exercises SET is_bilateral = false, updated_at = now()
WHERE id IN (SELECT id FROM bilateral_backfill_20260929 WHERE tbl = 'workout_exercises');

DROP TABLE IF EXISTS bilateral_backfill_20260929;
