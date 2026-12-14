-- +goose Up
-- Science library (epic #1630): curated research summaries. There is
-- deliberately no abstract column; abstracts are copyrighted and never shown.
CREATE TABLE IF NOT EXISTS studies (
    id              UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    doi             TEXT UNIQUE,
    pmid            TEXT UNIQUE,
    title           TEXT NOT NULL,
    authors         TEXT[] NOT NULL DEFAULT '{}',
    journal         TEXT NOT NULL DEFAULT '',
    published_on    DATE NOT NULL,
    article_url     TEXT NOT NULL,
    open_access_url TEXT,
    study_type      TEXT CHECK (study_type IN ('meta_analysis', 'systematic_review', 'rct', 'cohort',
                        'cross_sectional', 'case_series', 'narrative_review', 'other')),
    population      TEXT NOT NULL DEFAULT '',
    sample_size     INT CHECK (sample_size > 0),
    duration_weeks  NUMERIC CHECK (duration_weeks > 0),
    takeaway        TEXT NOT NULL DEFAULT '',
    details         TEXT NOT NULL DEFAULT '',
    limitations     TEXT NOT NULL DEFAULT '',
    status          TEXT NOT NULL DEFAULT 'draft' CHECK (status IN ('draft', 'published', 'archived')),
    ai_drafted      BOOLEAN NOT NULL DEFAULT false,
    reviewed_by     UUID REFERENCES users(id) ON DELETE SET NULL,
    published_at    TIMESTAMPTZ,
    -- Title, takeaway, details and tags. Tags live in study_tags, which a
    -- generated column cannot read, so StudyStore rewrites this on every save.
    search_vector   TSVECTOR NOT NULL DEFAULT ''::tsvector,
    created_at      TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at      TIMESTAMPTZ NOT NULL DEFAULT now(),
    CONSTRAINT studies_identifier_required CHECK (doi IS NOT NULL OR pmid IS NOT NULL),
    CONSTRAINT studies_published_at_set CHECK (status <> 'published' OR published_at IS NOT NULL)
);

CREATE INDEX IF NOT EXISTS studies_search_idx ON studies USING GIN (search_vector);
CREATE INDEX IF NOT EXISTS studies_status_published_on_idx ON studies (status, published_on DESC, id DESC);

-- The taxonomy is fixed; db.StudyTags is the Go copy of this list.
CREATE TABLE IF NOT EXISTS study_tags (
    study_id UUID NOT NULL REFERENCES studies(id) ON DELETE CASCADE,
    tag      TEXT NOT NULL CHECK (tag IN ('hypertrophy', 'strength', 'training_volume', 'training_frequency',
                 'rest_intervals', 'progressive_overload', 'proximity_to_failure', 'deload', 'recovery',
                 'sleep', 'protein', 'cardio', 'mobility', 'beginners', 'older_adults', 'women')),
    PRIMARY KEY (study_id, tag)
);

CREATE INDEX IF NOT EXISTS study_tags_tag_idx ON study_tags (tag);

-- +goose Down
DROP TABLE IF EXISTS study_tags;
DROP TABLE IF EXISTS studies;
