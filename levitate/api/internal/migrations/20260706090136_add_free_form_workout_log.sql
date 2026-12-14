-- +goose Up
ALTER TABLE workout_logs ALTER COLUMN workout_id DROP NOT NULL;
-- +goose Down
-- Free-form logs (workout_id IS NULL) are user data, and set_logs,
-- exercise_log_notes and activity_posts cascade from them, so rolling back
-- never deletes them: NOT NULL is restored only when none exist.
-- +goose StatementBegin
DO $$
BEGIN
    IF NOT EXISTS (SELECT 1 FROM workout_logs WHERE workout_id IS NULL) THEN
        ALTER TABLE workout_logs ALTER COLUMN workout_id SET NOT NULL;
    END IF;
END
$$;
-- +goose StatementEnd
