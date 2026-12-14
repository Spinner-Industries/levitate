-- A This Week entry pinned to weekdays (#3464), each 0 (Sunday) to 6
-- (Saturday) like the Sunday-anchored week_start. done_weekdays and
-- skipped_weekdays are the pinned days of this week's entry already settled;
-- a weekly repeat copies weekdays and starts the next week with both empty.

-- +goose Up

ALTER TABLE queued_workouts
    ADD COLUMN IF NOT EXISTS weekdays         INT[] NOT NULL DEFAULT '{}',
    ADD COLUMN IF NOT EXISTS done_weekdays    INT[] NOT NULL DEFAULT '{}',
    ADD COLUMN IF NOT EXISTS skipped_weekdays INT[] NOT NULL DEFAULT '{}';

-- +goose Down

ALTER TABLE queued_workouts
    DROP COLUMN IF EXISTS weekdays,
    DROP COLUMN IF EXISTS done_weekdays,
    DROP COLUMN IF EXISTS skipped_weekdays;
