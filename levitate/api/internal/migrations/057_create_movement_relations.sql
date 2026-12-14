-- +goose Up
CREATE TABLE IF NOT EXISTS movement_relations (
    id                 UUID        PRIMARY KEY DEFAULT gen_random_uuid(),
    parent_movement_id UUID        NOT NULL REFERENCES movements(id) ON DELETE CASCADE,
    child_movement_id  UUID        NOT NULL REFERENCES movements(id) ON DELETE CASCADE,
    type               TEXT        NOT NULL CHECK (type IN ('variation', 'regression', 'progression')),
    created_by         UUID        NOT NULL REFERENCES user_profiles(id) ON DELETE CASCADE,
    created_at         TIMESTAMPTZ NOT NULL DEFAULT now(),
    UNIQUE (parent_movement_id, child_movement_id, type)
);

-- migration 050 may have already created this table without created_by / created_at
ALTER TABLE movement_relations ADD COLUMN IF NOT EXISTS created_by UUID REFERENCES user_profiles(id) ON DELETE CASCADE;
ALTER TABLE movement_relations ADD COLUMN IF NOT EXISTS created_at TIMESTAMPTZ NOT NULL DEFAULT now();

CREATE INDEX IF NOT EXISTS movement_relations_parent_idx ON movement_relations (parent_movement_id);
CREATE INDEX IF NOT EXISTS movement_relations_child_idx  ON movement_relations (child_movement_id);

-- +goose Down
DROP TABLE IF EXISTS movement_relations;
