-- +goose Up
CREATE TABLE IF NOT EXISTS coach_profiles (
    id           UUID PRIMARY KEY REFERENCES user_profiles(id) ON DELETE CASCADE,
    bio          TEXT NOT NULL DEFAULT '',
    specialties  TEXT[] NOT NULL DEFAULT '{}',
    photo_url    TEXT,
    is_listed    BOOLEAN NOT NULL DEFAULT false,
    approved_at  TIMESTAMPTZ,
    approved_by  UUID REFERENCES user_profiles(id) ON DELETE SET NULL,
    created_at   TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at   TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE INDEX IF NOT EXISTS idx_coach_profiles_marketplace
    ON coach_profiles (is_listed, approved_at)
    WHERE is_listed = true AND approved_at IS NOT NULL;

-- +goose Down
DROP TABLE IF EXISTS coach_profiles;
