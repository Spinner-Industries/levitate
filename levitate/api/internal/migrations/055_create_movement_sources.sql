-- +goose Up
CREATE TABLE IF NOT EXISTS movement_sources (
    id           UUID        PRIMARY KEY DEFAULT gen_random_uuid(),
    movement_id  UUID        NOT NULL REFERENCES movements(id) ON DELETE CASCADE,
    type         TEXT        NOT NULL CHECK (type IN ('study', 'article', 'expert', 'textbook')),
    title        TEXT        NOT NULL,
    author       TEXT,
    url          TEXT,
    publisher    TEXT,
    published_at DATE,
    is_verified  BOOLEAN     NOT NULL DEFAULT false,
    added_by     UUID        NOT NULL REFERENCES user_profiles(id) ON DELETE CASCADE,
    created_at   TIMESTAMPTZ NOT NULL DEFAULT now()
);

-- migration 050 may have already created this table without created_at
ALTER TABLE movement_sources ADD COLUMN IF NOT EXISTS created_at TIMESTAMPTZ NOT NULL DEFAULT now();

CREATE INDEX IF NOT EXISTS movement_sources_movement_idx ON movement_sources (movement_id);

-- +goose Down
DROP TABLE IF EXISTS movement_sources;
