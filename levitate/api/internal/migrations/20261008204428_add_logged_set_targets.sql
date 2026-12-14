-- +goose Up
-- ADR 031 Task 5. A numeric target load for per-set prescriptions, alongside the
-- free-text weight_hint (which stays for notes like "bodyweight" or "light band").
-- A load is meaningless without its unit, so the unit is stored with it.
ALTER TABLE workout_exercise_sets ADD COLUMN IF NOT EXISTS target_weight DOUBLE PRECISION;
ALTER TABLE workout_exercise_sets ADD COLUMN IF NOT EXISTS target_weight_unit TEXT;

-- The prescription shown when each set was logged, snapshotted rather than joined
-- back: workouts are append-only versioned, so a join would rewrite history when
-- a workout is edited. target_weight is in the set's own weight_unit. Existing
-- rows and free-form sets leave these null.
ALTER TABLE set_logs ADD COLUMN IF NOT EXISTS target_weight DOUBLE PRECISION;
ALTER TABLE set_logs ADD COLUMN IF NOT EXISTS target_reps_lo INT;
ALTER TABLE set_logs ADD COLUMN IF NOT EXISTS target_reps_hi INT;
ALTER TABLE set_logs ADD COLUMN IF NOT EXISTS target_rir_lo INT;
ALTER TABLE set_logs ADD COLUMN IF NOT EXISTS target_rir_hi INT;

-- +goose Down
ALTER TABLE set_logs DROP COLUMN IF EXISTS target_rir_hi;
ALTER TABLE set_logs DROP COLUMN IF EXISTS target_rir_lo;
ALTER TABLE set_logs DROP COLUMN IF EXISTS target_reps_hi;
ALTER TABLE set_logs DROP COLUMN IF EXISTS target_reps_lo;
ALTER TABLE set_logs DROP COLUMN IF EXISTS target_weight;
ALTER TABLE workout_exercise_sets DROP COLUMN IF EXISTS target_weight_unit;
ALTER TABLE workout_exercise_sets DROP COLUMN IF EXISTS target_weight;
