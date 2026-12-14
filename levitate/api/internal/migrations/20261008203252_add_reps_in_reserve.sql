-- +goose NO TRANSACTION
-- +goose Up
-- Reps in reserve (0–5, where 5 means "5 or more") alongside set-level RPE.
-- Both vocabularies are kept permanently (ADR 031): the API converts between
-- them on every write, so nothing here is dropped. RPE → RIR clamps to 0–5,
-- and the prescription bounds invert (target_rir_lo comes from target_rpe_hi).
-- RPE 0 is not backfilled: the scale starts at 1, and older iOS builds wrote
-- rpe_right = 0 as an "unset" placeholder on every unilateral set.
ALTER TABLE set_logs ADD COLUMN IF NOT EXISTS rir INT;
ALTER TABLE set_logs ADD COLUMN IF NOT EXISTS rir_right INT;
ALTER TABLE workout_exercise_sets ADD COLUMN IF NOT EXISTS target_rir_lo INT;
ALTER TABLE workout_exercise_sets ADD COLUMN IF NOT EXISTS target_rir_hi INT;

-- set_logs holds every historical set, so its backfill commits in batches
-- (hence NO TRANSACTION above): one UPDATE over the whole table would hold a
-- row lock on every set until the migration commits, blocking set logging for
-- the length of the deploy.
-- +goose StatementBegin
DO $$
BEGIN
    LOOP
        UPDATE set_logs SET rir = LEAST(GREATEST(10 - rpe, 0), 5)
        WHERE id IN (SELECT id FROM set_logs WHERE rir IS NULL AND rpe > 0 LIMIT 5000);
        EXIT WHEN NOT FOUND;
        COMMIT;
    END LOOP;
    LOOP
        UPDATE set_logs SET rir_right = LEAST(GREATEST(10 - rpe_right, 0), 5)
        WHERE id IN (SELECT id FROM set_logs WHERE rir_right IS NULL AND rpe_right > 0 LIMIT 5000);
        EXIT WHEN NOT FOUND;
        COMMIT;
    END LOOP;
END $$;
-- +goose StatementEnd
UPDATE workout_exercise_sets SET target_rir_lo = LEAST(GREATEST(10 - target_rpe_hi, 0), 5)
WHERE target_rir_lo IS NULL AND target_rpe_hi > 0;
UPDATE workout_exercise_sets SET target_rir_hi = LEAST(GREATEST(10 - target_rpe_lo, 0), 5)
WHERE target_rir_hi IS NULL AND target_rpe_lo > 0;

-- +goose Down
ALTER TABLE workout_exercise_sets DROP COLUMN IF EXISTS target_rir_hi;
ALTER TABLE workout_exercise_sets DROP COLUMN IF EXISTS target_rir_lo;
ALTER TABLE set_logs DROP COLUMN IF EXISTS rir_right;
ALTER TABLE set_logs DROP COLUMN IF EXISTS rir;
