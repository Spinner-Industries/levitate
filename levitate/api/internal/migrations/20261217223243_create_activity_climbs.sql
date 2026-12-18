-- +goose Up
-- The routes climbed on a day of climbing, in the order they were done. An
-- import (Mountain Project's tick export) writes them; grade is as the source
-- wrote it (5.10b, V4), style and lead_style as the source gave them, and
-- location the area path as text. A re-import matches a climb by its route
-- URL, so it adds only ticks it has not seen.
CREATE TABLE IF NOT EXISTS activity_climbs (
    id            UUID             PRIMARY KEY DEFAULT gen_random_uuid(),
    activity_id   UUID             NOT NULL REFERENCES activities(id) ON DELETE CASCADE,
    position      INT              NOT NULL CHECK (position >= 0),
    route_name    TEXT             NOT NULL,
    grade         TEXT,
    route_type    TEXT             NOT NULL DEFAULT 'other'
                  CHECK (route_type IN ('sport', 'trad', 'boulder', 'top_rope', 'alpine', 'other')),
    style         TEXT             CHECK (style IN ('lead', 'follow', 'top_rope', 'solo', 'send', 'attempt')),
    lead_style    TEXT             CHECK (lead_style IN ('onsight', 'flash', 'redpoint', 'pinkpoint', 'fell_hung')),
    pitches       INT              NOT NULL DEFAULT 1 CHECK (pitches >= 1),
    length_meters DOUBLE PRECISION CHECK (length_meters >= 0),
    location      TEXT,
    notes         TEXT,
    stars         SMALLINT         CHECK (stars BETWEEN 0 AND 4),
    external_url  TEXT,
    created_at    TIMESTAMPTZ      NOT NULL DEFAULT now()
);

CREATE INDEX IF NOT EXISTS activity_climbs_activity_position
    ON activity_climbs (activity_id, position);

-- +goose Down
DROP TABLE IF EXISTS activity_climbs;
