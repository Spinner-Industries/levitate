-- +goose Up
-- ScheduledWorkout is the universal scheduling primitive.
-- standalone: enrollment_id is NULL, week_number/day_in_week are NULL
-- from progression: enrollment_id is set, week_number/day_in_week are set
-- workout_id references a specific version of a workout (pinned at scheduling time).
-- enrollment_id has no FK constraint yet; the progression_enrollments table will be
-- added in a later migration and the constraint can be added then.

CREATE TABLE scheduled_workouts (
    id            UUID        PRIMARY KEY DEFAULT gen_random_uuid(),
    user_id       UUID        NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    workout_id    UUID        REFERENCES workouts(id) ON DELETE SET NULL,
    enrollment_id UUID,
    date          DATE        NOT NULL,
    week_number   SMALLINT,
    day_in_week   SMALLINT,
    notes         TEXT,
    created_at    TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at    TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE INDEX scheduled_workouts_user_date_idx ON scheduled_workouts (user_id, date);

-- +goose Down
DROP TABLE IF EXISTS scheduled_workouts;
