-- +goose Up
ALTER TABLE set_logs
    ADD COLUMN weight_right           DOUBLE PRECISION,
    ADD COLUMN reps_right             INT,
    ADD COLUMN duration_seconds_right INT,
    ADD COLUMN distance_right         DOUBLE PRECISION;

-- +goose Down
ALTER TABLE set_logs
    DROP COLUMN weight_right,
    DROP COLUMN reps_right,
    DROP COLUMN duration_seconds_right,
    DROP COLUMN distance_right;
