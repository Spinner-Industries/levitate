-- +goose Up
-- A report is a bug or an idea for a feature; a bug may say what the person
-- expected to happen. Reports sent before the app asked are bugs.
ALTER TABLE bug_reports
    ADD COLUMN IF NOT EXISTS kind TEXT NOT NULL DEFAULT 'bug' CHECK (kind IN ('bug', 'idea')),
    ADD COLUMN IF NOT EXISTS expected TEXT;

-- +goose Down
ALTER TABLE bug_reports
    DROP COLUMN IF EXISTS expected,
    DROP COLUMN IF EXISTS kind;
