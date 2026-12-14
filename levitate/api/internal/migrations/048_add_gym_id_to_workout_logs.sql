-- +goose Up
ALTER TABLE workout_logs
    ADD COLUMN gym_id UUID REFERENCES gyms(id) ON DELETE SET NULL;

-- +goose Down
ALTER TABLE workout_logs DROP COLUMN IF EXISTS gym_id;
