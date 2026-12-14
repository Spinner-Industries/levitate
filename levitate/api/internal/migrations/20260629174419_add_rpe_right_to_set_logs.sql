-- +goose Up
-- Per-side RPE for unilateral set logging (mirrors weight_right/reps_right added
-- in 085). Nullable; existing rows and bilateral sets leave it NULL.
ALTER TABLE set_logs ADD COLUMN IF NOT EXISTS rpe_right INT;

-- +goose Down
ALTER TABLE set_logs DROP COLUMN IF EXISTS rpe_right;
