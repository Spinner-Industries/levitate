-- +goose Up
-- Deleting media from the admin review page clears the source column, so the
-- original URL or bytes are archived here first. Without this, a misclick is
-- unrecoverable: there is no cloud provider behind this database, and the
-- 2026-09-09 cleanup of 107 movement video URLs needed a hand-rolled dump to be
-- reversible at all.
--
-- Rows are the pre-deletion copy, not a tombstone: restoring one writes `url`
-- or `content` back to the column named by (entity_type, kind).
CREATE TABLE IF NOT EXISTS deleted_media (
    id           uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    entity_type  text NOT NULL CHECK (entity_type IN ('movement', 'workout_exercise', 'machine_type')),
    entity_id    uuid NOT NULL,
    name         text NOT NULL,
    kind         text NOT NULL CHECK (kind IN ('photo', 'video', 'image')),
    -- Exactly one of url/content carries the payload: url for link media,
    -- content for stored photo bytes.
    url          text,
    content      bytea,
    fingerprint  text NOT NULL,
    -- The admin who deleted it. SET NULL rather than CASCADE so closing an
    -- account never destroys the archive it is the only copy of.
    deleted_by   uuid REFERENCES users(id) ON DELETE SET NULL,
    deleted_at   timestamptz NOT NULL DEFAULT now()
);

-- Restores look up by the entity whose column needs writing back.
CREATE INDEX IF NOT EXISTS deleted_media_entity_idx ON deleted_media (entity_type, entity_id, kind);

-- +goose Down
DROP TABLE IF EXISTS deleted_media;
