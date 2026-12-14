-- +goose Up
CREATE TABLE IF NOT EXISTS movement_votes (
    id           UUID        PRIMARY KEY DEFAULT gen_random_uuid(),
    movement_id  UUID        NOT NULL REFERENCES movements(id) ON DELETE CASCADE,
    user_id      UUID        NOT NULL REFERENCES user_profiles(id) ON DELETE CASCADE,
    value        INT         NOT NULL CHECK (value IN (1, -1)),
    created_at   TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at   TIMESTAMPTZ NOT NULL DEFAULT now(),
    UNIQUE (movement_id, user_id)
);

-- migration 050 may have already created this table without created_at / updated_at
ALTER TABLE movement_votes ADD COLUMN IF NOT EXISTS created_at TIMESTAMPTZ NOT NULL DEFAULT now();
ALTER TABLE movement_votes ADD COLUMN IF NOT EXISTS updated_at TIMESTAMPTZ NOT NULL DEFAULT now();

CREATE INDEX IF NOT EXISTS movement_votes_movement_idx ON movement_votes (movement_id);

-- +goose Down
DROP TABLE IF EXISTS movement_votes;
