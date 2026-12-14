-- +goose Up
-- #2546 (ADR 060): public identity for the social layer. handle is stored
-- lower-cased by the handler; the index on lower(handle) makes uniqueness
-- case-insensitive whatever writes it. follow_approval is on by default so a
-- new profile's followers must be accepted. activity_visibility is
-- 'followers' or 'private'.
ALTER TABLE user_profiles ADD COLUMN IF NOT EXISTS handle TEXT;
ALTER TABLE user_profiles ADD COLUMN IF NOT EXISTS display_name TEXT;
ALTER TABLE user_profiles ADD COLUMN IF NOT EXISTS bio TEXT;
ALTER TABLE user_profiles ADD COLUMN IF NOT EXISTS follow_approval BOOLEAN NOT NULL DEFAULT true;
ALTER TABLE user_profiles ADD COLUMN IF NOT EXISTS activity_visibility TEXT NOT NULL DEFAULT 'followers'
    CHECK (activity_visibility IN ('followers', 'private'));

CREATE UNIQUE INDEX IF NOT EXISTS user_profiles_handle_lower_idx ON user_profiles (lower(handle));

-- Avatars live in Postgres like user_documents: client-resized, at most
-- 200 KB, served with an ETag.
CREATE TABLE IF NOT EXISTS user_avatars (
    user_id      UUID        PRIMARY KEY REFERENCES user_profiles(id) ON DELETE CASCADE,
    content_type TEXT        NOT NULL,
    data         BYTEA       NOT NULL,
    updated_at   TIMESTAMPTZ NOT NULL DEFAULT now()
);

-- +goose Down
DROP TABLE IF EXISTS user_avatars;
DROP INDEX IF EXISTS user_profiles_handle_lower_idx;
ALTER TABLE user_profiles DROP COLUMN IF EXISTS activity_visibility;
ALTER TABLE user_profiles DROP COLUMN IF EXISTS follow_approval;
ALTER TABLE user_profiles DROP COLUMN IF EXISTS bio;
ALTER TABLE user_profiles DROP COLUMN IF EXISTS display_name;
ALTER TABLE user_profiles DROP COLUMN IF EXISTS handle;
