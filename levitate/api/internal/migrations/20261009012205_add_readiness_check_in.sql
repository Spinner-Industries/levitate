-- +goose Up
-- ADR 031 Task 9: an optional, self-reported readiness check-in asked when a
-- session starts. Each answer is a 1–5 ordinal: sleep quality (1 poor, 5 great),
-- soreness of the muscles being trained (1 none, 5 very sore) and energy
-- (1 drained, 5 great). Nullable: every question is skippable, the check-in can
-- be turned off, and older clients send none.
ALTER TABLE workout_logs ADD COLUMN IF NOT EXISTS readiness_sleep SMALLINT
    CHECK (readiness_sleep BETWEEN 1 AND 5);
ALTER TABLE workout_logs ADD COLUMN IF NOT EXISTS readiness_soreness SMALLINT
    CHECK (readiness_soreness BETWEEN 1 AND 5);
ALTER TABLE workout_logs ADD COLUMN IF NOT EXISTS readiness_energy SMALLINT
    CHECK (readiness_energy BETWEEN 1 AND 5);

-- +goose Down
ALTER TABLE workout_logs DROP COLUMN IF EXISTS readiness_energy;
ALTER TABLE workout_logs DROP COLUMN IF EXISTS readiness_soreness;
ALTER TABLE workout_logs DROP COLUMN IF EXISTS readiness_sleep;
