-- +goose Up
-- #2682 (ADR 064): a copy made by accepting a workout share has origin
-- 'shared'. It can be edited, run and logged, but never sent on or
-- published, so it can never be professional.
ALTER TABLE workouts DROP CONSTRAINT IF EXISTS workouts_origin_check;
ALTER TABLE workouts ADD CONSTRAINT workouts_origin_check
    CHECK (origin IN ('user', 'ai', 'marketplace', 'coach', 'shared'));
ALTER TABLE workouts DROP CONSTRAINT IF EXISTS workouts_shared_not_professional;
ALTER TABLE workouts ADD CONSTRAINT workouts_shared_not_professional
    CHECK (origin <> 'shared' OR workout_type <> 'professional');

-- +goose Down
ALTER TABLE workouts DROP CONSTRAINT IF EXISTS workouts_shared_not_professional;
UPDATE workouts SET origin = 'user' WHERE origin = 'shared';
ALTER TABLE workouts DROP CONSTRAINT IF EXISTS workouts_origin_check;
ALTER TABLE workouts ADD CONSTRAINT workouts_origin_check
    CHECK (origin IN ('user', 'ai', 'marketplace', 'coach'));
