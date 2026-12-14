-- +goose Up
-- #2664 (ADR 062): how a section runs in a session. NULL is the athlete's
-- choice; existing sections stay NULL.
ALTER TABLE workout_sections ADD COLUMN IF NOT EXISTS session_mode TEXT NULL;
ALTER TABLE workout_sections DROP CONSTRAINT IF EXISTS workout_sections_session_mode_check;
ALTER TABLE workout_sections ADD CONSTRAINT workout_sections_session_mode_check
    CHECK (session_mode IN ('youLead', 'appLeads'));

-- +goose Down
ALTER TABLE workout_sections DROP CONSTRAINT IF EXISTS workout_sections_session_mode_check;
ALTER TABLE workout_sections DROP COLUMN IF EXISTS session_mode;
