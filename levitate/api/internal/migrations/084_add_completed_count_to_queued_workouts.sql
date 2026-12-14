-- +goose Up

ALTER TABLE queued_workouts
    ADD COLUMN IF NOT EXISTS completed_count INT         NOT NULL DEFAULT 0,
    ADD COLUMN IF NOT EXISTS updated_at      TIMESTAMPTZ NOT NULL DEFAULT now();

-- +goose Down

ALTER TABLE queued_workouts
    DROP COLUMN IF EXISTS completed_count,
    DROP COLUMN IF EXISTS updated_at;
