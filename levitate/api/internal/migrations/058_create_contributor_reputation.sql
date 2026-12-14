-- +goose Up
CREATE TABLE IF NOT EXISTS contributor_reputation (
    user_id         UUID    PRIMARY KEY REFERENCES user_profiles(id) ON DELETE CASCADE,
    score           INT     NOT NULL DEFAULT 0,
    accepted_edits  INT     NOT NULL DEFAULT 0,
    rejected_edits  INT     NOT NULL DEFAULT 0,
    flags_received  INT     NOT NULL DEFAULT 0,
    updated_at      TIMESTAMPTZ NOT NULL DEFAULT now()
);

-- migration 050 may have already created this table without updated_at
ALTER TABLE contributor_reputation ADD COLUMN IF NOT EXISTS updated_at TIMESTAMPTZ NOT NULL DEFAULT now();

-- +goose Down
DROP TABLE IF EXISTS contributor_reputation;
