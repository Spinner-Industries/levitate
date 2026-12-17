-- +goose Up
-- Something done outside a workout: a ride, a day of climbing. Entered by hand
-- (source 'manual') or imported, where (source, external_id) names the row at
-- its origin so a second import finds it. local_date is the day in the user's
-- time zone, which the week buckets by. Private to the user.
CREATE TABLE IF NOT EXISTS activities (
    id                    UUID        PRIMARY KEY DEFAULT gen_random_uuid(),
    user_id               UUID        NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    sport                 TEXT        NOT NULL REFERENCES sports(name) ON UPDATE CASCADE,
    name                  TEXT        NOT NULL,
    started_at            TIMESTAMPTZ NOT NULL,
    local_date            DATE        NOT NULL,
    duration_seconds      INT         CHECK (duration_seconds >= 0),
    moving_seconds        INT         CHECK (moving_seconds >= 0),
    distance_meters       DOUBLE PRECISION CHECK (distance_meters >= 0),
    elevation_gain_meters DOUBLE PRECISION CHECK (elevation_gain_meters >= 0),
    notes                 TEXT,
    source                TEXT        NOT NULL DEFAULT 'manual' CHECK (source IN ('manual', 'strava', 'mountain_project')),
    external_id           TEXT,
    external_url          TEXT,
    created_at            TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at            TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE UNIQUE INDEX IF NOT EXISTS activities_user_source_external
    ON activities (user_id, source, external_id) WHERE external_id IS NOT NULL;

CREATE INDEX IF NOT EXISTS activities_user_local_date
    ON activities (user_id, local_date DESC);

-- An imported activity the user deleted, so the next import skips it.
CREATE TABLE IF NOT EXISTS activity_tombstones (
    user_id     UUID        NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    source      TEXT        NOT NULL,
    external_id TEXT        NOT NULL,
    deleted_at  TIMESTAMPTZ NOT NULL DEFAULT now(),
    PRIMARY KEY (user_id, source, external_id)
);

-- +goose Down
DROP TABLE IF EXISTS activity_tombstones;
DROP TABLE IF EXISTS activities;
