-- +goose Up
ALTER TABLE set_logs ADD COLUMN rpe INT;

-- +goose Down
ALTER TABLE set_logs DROP COLUMN rpe;
