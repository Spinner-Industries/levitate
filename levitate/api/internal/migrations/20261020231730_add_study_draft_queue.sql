-- +goose Up
-- Science drafts through an agent queue (ADR 046): the studies table is the
-- queue. draft_state IS NULL means nothing is pending: the study is drafted,
-- or was written by hand.
ALTER TABLE studies
    ADD COLUMN IF NOT EXISTS draft_state TEXT CHECK (draft_state IN ('queued', 'drafting', 'failed')),
    ADD COLUMN IF NOT EXISTS draft_error TEXT,
    ADD COLUMN IF NOT EXISTS draft_attempts INT NOT NULL DEFAULT 0,
    ADD COLUMN IF NOT EXISTS draft_claimed_at TIMESTAMPTZ,
    ADD COLUMN IF NOT EXISTS draft_requested_by UUID REFERENCES users(id) ON DELETE SET NULL;

-- +goose Down
ALTER TABLE studies
    DROP COLUMN IF EXISTS draft_requested_by,
    DROP COLUMN IF EXISTS draft_claimed_at,
    DROP COLUMN IF EXISTS draft_attempts,
    DROP COLUMN IF EXISTS draft_error,
    DROP COLUMN IF EXISTS draft_state;
