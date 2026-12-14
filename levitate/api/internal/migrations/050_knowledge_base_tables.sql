-- +goose Up

-- ─────────────────────────────────────────────────────────────────────────────
-- Extend movements with knowledge-base fields
-- ─────────────────────────────────────────────────────────────────────────────
ALTER TABLE movements
    ADD COLUMN IF NOT EXISTS slug              TEXT UNIQUE,
    ADD COLUMN IF NOT EXISTS secondary_muscles JSONB,
    ADD COLUMN IF NOT EXISTS equipment         JSONB,
    ADD COLUMN IF NOT EXISTS common_mistakes   TEXT,
    ADD COLUMN IF NOT EXISTS cues              TEXT,
    ADD COLUMN IF NOT EXISTS force_type        TEXT,
    ADD COLUMN IF NOT EXISTS mechanics         TEXT,
    ADD COLUMN IF NOT EXISTS status            TEXT NOT NULL DEFAULT 'published'
                                               CHECK (status IN ('draft','review','published','deprecated')),
    ADD COLUMN IF NOT EXISTS current_revision_id UUID;

CREATE INDEX IF NOT EXISTS movements_slug_idx   ON movements (slug);
CREATE INDEX IF NOT EXISTS movements_status_idx ON movements (status);

-- ─────────────────────────────────────────────────────────────────────────────
-- movement_revisions
-- ─────────────────────────────────────────────────────────────────────────────
CREATE TABLE movement_revisions (
    id               UUID        PRIMARY KEY DEFAULT gen_random_uuid(),
    movement_id      UUID        NOT NULL REFERENCES movements(id) ON DELETE CASCADE,
    version          INT         NOT NULL,
    description      TEXT,
    instructions     JSONB,
    common_mistakes  TEXT,
    cues             TEXT,
    change_summary   TEXT,
    created_by       UUID        REFERENCES user_profiles(id) ON DELETE SET NULL,
    created_at       TIMESTAMPTZ NOT NULL DEFAULT now(),
    status           TEXT        NOT NULL DEFAULT 'pending'
                                 CHECK (status IN ('pending','approved','rejected')),
    reviewed_by      UUID        REFERENCES user_profiles(id) ON DELETE SET NULL,
    reviewed_at      TIMESTAMPTZ,
    review_note      TEXT,
    UNIQUE (movement_id, version)
);

CREATE INDEX movement_revisions_movement_id_idx ON movement_revisions (movement_id);
CREATE INDEX movement_revisions_status_idx      ON movement_revisions (status);

-- Wire the FK now that movement_revisions exists
ALTER TABLE movements
    ADD CONSTRAINT movements_current_revision_id_fkey
    FOREIGN KEY (current_revision_id) REFERENCES movement_revisions(id) ON DELETE SET NULL;

-- ─────────────────────────────────────────────────────────────────────────────
-- movement_sources
-- ─────────────────────────────────────────────────────────────────────────────
CREATE TABLE movement_sources (
    id           UUID        PRIMARY KEY DEFAULT gen_random_uuid(),
    movement_id  UUID        NOT NULL REFERENCES movements(id) ON DELETE CASCADE,
    type         TEXT        NOT NULL CHECK (type IN ('study','article','expert','textbook')),
    title        TEXT        NOT NULL,
    author       TEXT,
    url          TEXT,
    publisher    TEXT,
    published_at DATE,
    is_verified  BOOLEAN     NOT NULL DEFAULT false,
    added_by     UUID        REFERENCES user_profiles(id) ON DELETE SET NULL
);

CREATE INDEX movement_sources_movement_id_idx ON movement_sources (movement_id);

-- ─────────────────────────────────────────────────────────────────────────────
-- movement_votes
-- ─────────────────────────────────────────────────────────────────────────────
CREATE TABLE movement_votes (
    id          UUID        PRIMARY KEY DEFAULT gen_random_uuid(),
    movement_id UUID        NOT NULL REFERENCES movements(id) ON DELETE CASCADE,
    user_id     UUID        NOT NULL REFERENCES user_profiles(id) ON DELETE CASCADE,
    value       INT         NOT NULL CHECK (value IN (1, -1)),
    UNIQUE (movement_id, user_id)
);

CREATE INDEX movement_votes_movement_id_idx ON movement_votes (movement_id);

-- ─────────────────────────────────────────────────────────────────────────────
-- movement_relations
-- ─────────────────────────────────────────────────────────────────────────────
CREATE TABLE movement_relations (
    id                 UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    parent_movement_id UUID NOT NULL REFERENCES movements(id) ON DELETE CASCADE,
    child_movement_id  UUID NOT NULL REFERENCES movements(id) ON DELETE CASCADE,
    type               TEXT NOT NULL CHECK (type IN ('variation','regression','progression')),
    UNIQUE (parent_movement_id, child_movement_id, type)
);

CREATE INDEX movement_relations_parent_idx ON movement_relations (parent_movement_id);
CREATE INDEX movement_relations_child_idx  ON movement_relations (child_movement_id);

-- ─────────────────────────────────────────────────────────────────────────────
-- contributor_reputation
-- ─────────────────────────────────────────────────────────────────────────────
CREATE TABLE contributor_reputation (
    user_id         UUID PRIMARY KEY REFERENCES user_profiles(id) ON DELETE CASCADE,
    score           INT  NOT NULL DEFAULT 0,
    accepted_edits  INT  NOT NULL DEFAULT 0,
    rejected_edits  INT  NOT NULL DEFAULT 0,
    flags_received  INT  NOT NULL DEFAULT 0
);

-- +goose Down

ALTER TABLE movements DROP CONSTRAINT IF EXISTS movements_current_revision_id_fkey;

DROP TABLE IF EXISTS contributor_reputation;
DROP TABLE IF EXISTS movement_relations;
DROP TABLE IF EXISTS movement_votes;
DROP TABLE IF EXISTS movement_sources;
DROP TABLE IF EXISTS movement_revisions;

DROP INDEX IF EXISTS movements_status_idx;
DROP INDEX IF EXISTS movements_slug_idx;

ALTER TABLE movements
    DROP COLUMN IF EXISTS current_revision_id,
    DROP COLUMN IF EXISTS status,
    DROP COLUMN IF EXISTS mechanics,
    DROP COLUMN IF EXISTS force_type,
    DROP COLUMN IF EXISTS cues,
    DROP COLUMN IF EXISTS common_mistakes,
    DROP COLUMN IF EXISTS equipment,
    DROP COLUMN IF EXISTS secondary_muscles,
    DROP COLUMN IF EXISTS slug;
