-- +goose Up

-- Existing gyms are private per-user rows (some are homes with addresses): drop them.
-- workout_logs.gym_id is ON DELETE SET NULL, so logs keep everything but the gym.
DELETE FROM gyms;

ALTER TABLE gyms DROP COLUMN IF EXISTS user_id;
ALTER TABLE gyms DROP COLUMN IF EXISTS notes;
ALTER TABLE gyms
    ADD COLUMN IF NOT EXISTS city           TEXT,
    ADD COLUMN IF NOT EXISTS region         TEXT,
    ADD COLUMN IF NOT EXISTS country        TEXT,      -- ISO 3166-1 alpha-2
    ADD COLUMN IF NOT EXISTS latitude       DOUBLE PRECISION,
    ADD COLUMN IF NOT EXISTS longitude      DOUBLE PRECISION,
    ADD COLUMN IF NOT EXISTS website        TEXT,
    ADD COLUMN IF NOT EXISTS catalog_status TEXT NOT NULL DEFAULT 'private'
        CHECK (catalog_status IN ('private','pending','approved','rejected')),
    ADD COLUMN IF NOT EXISTS catalog_note   TEXT,
    ADD COLUMN IF NOT EXISTS created_by     UUID REFERENCES users(id) ON DELETE SET NULL;
CREATE INDEX IF NOT EXISTS gyms_catalog_status_idx ON gyms (catalog_status);
CREATE INDEX IF NOT EXISTS gyms_name_lower_idx ON gyms (lower(name));

CREATE TABLE IF NOT EXISTS user_gyms (
    user_id    UUID NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    gym_id     UUID NOT NULL REFERENCES gyms(id)  ON DELETE CASCADE,
    notes      TEXT,                                  -- private to the member
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    PRIMARY KEY (user_id, gym_id)
);
ALTER TABLE user_gyms OWNER TO app_migrate;
CREATE INDEX IF NOT EXISTS user_gyms_gym_id_idx ON user_gyms (gym_id);

-- +goose Down

DROP TABLE IF EXISTS user_gyms;
DROP INDEX IF EXISTS gyms_name_lower_idx;
DROP INDEX IF EXISTS gyms_catalog_status_idx;
ALTER TABLE gyms
    DROP COLUMN IF EXISTS created_by,
    DROP COLUMN IF EXISTS catalog_note,
    DROP COLUMN IF EXISTS catalog_status,
    DROP COLUMN IF EXISTS website,
    DROP COLUMN IF EXISTS longitude,
    DROP COLUMN IF EXISTS latitude,
    DROP COLUMN IF EXISTS country,
    DROP COLUMN IF EXISTS region,
    DROP COLUMN IF EXISTS city;
ALTER TABLE gyms ADD COLUMN IF NOT EXISTS notes TEXT;
ALTER TABLE gyms ADD COLUMN IF NOT EXISTS user_id UUID REFERENCES users(id) ON DELETE CASCADE;
