-- +goose Up
CREATE TABLE progression_enrollments (
    id                  UUID        PRIMARY KEY DEFAULT gen_random_uuid(),
    user_id             UUID        NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    progression_id      UUID        NOT NULL REFERENCES progressions(id) ON DELETE CASCADE,
    assigned_by_user_id UUID        REFERENCES users(id) ON DELETE SET NULL,
    start_date          DATE        NOT NULL DEFAULT CURRENT_DATE,
    status              TEXT        NOT NULL DEFAULT 'active'
                                    CHECK (status IN ('active', 'completed', 'paused')),
    last_scheduled_week SMALLINT    NOT NULL DEFAULT 0,
    created_at          TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at          TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE INDEX progression_enrollments_user_idx       ON progression_enrollments (user_id);
CREATE INDEX progression_enrollments_progression_idx ON progression_enrollments (progression_id);

-- Add the FK constraint that was deferred in migration 035.
ALTER TABLE scheduled_workouts
    ADD CONSTRAINT scheduled_workouts_enrollment_id_fkey
    FOREIGN KEY (enrollment_id) REFERENCES progression_enrollments(id) ON DELETE CASCADE;

-- +goose Down
ALTER TABLE scheduled_workouts
    DROP CONSTRAINT IF EXISTS scheduled_workouts_enrollment_id_fkey;
DROP TABLE IF EXISTS progression_enrollments;
