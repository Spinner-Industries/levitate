-- +goose Up
CREATE TABLE IF NOT EXISTS media_reviews (
    entity_type text NOT NULL CHECK (entity_type IN ('movement', 'workout_exercise', 'machine_type')),
    entity_id uuid NOT NULL,
    kind text NOT NULL CHECK (kind IN ('photo', 'video', 'image')),
    fingerprint text NOT NULL,
    status text NOT NULL CHECK (status IN ('owner_created', 'unverified')),
    reviewed_by uuid REFERENCES users(id) ON DELETE SET NULL,
    reviewed_at timestamptz NOT NULL DEFAULT now(),
    PRIMARY KEY (entity_type, entity_id, kind)
);

-- Decisions apply only to the exact bytes/URL reviewed. Missing decisions and
-- replacements fail closed without modifying or deleting the original media.
-- +goose StatementBegin
CREATE OR REPLACE FUNCTION media_verified(entity text, item uuid, media_kind text, content bytea)
RETURNS boolean LANGUAGE sql STABLE AS $$
    SELECT EXISTS (SELECT 1 FROM media_reviews r
        WHERE r.entity_type = entity AND r.entity_id = item AND r.kind = media_kind
        AND r.fingerprint = encode(sha256(content), 'hex') AND r.status = 'owner_created');
$$;
-- +goose StatementEnd

CREATE OR REPLACE VIEW admin_media_inventory AS
SELECT 'movement'::text AS entity_type, m.id AS entity_id, m.name,
       a.kind, a.url, a.content, encode(sha256(a.content), 'hex') AS fingerprint
FROM movements m CROSS JOIN LATERAL (VALUES
    ('photo'::text, NULL::text, m.photo),
    ('video'::text, m.video_url, convert_to(m.video_url, 'UTF8'))
) a(kind, url, content) WHERE octet_length(a.content) > 0
UNION ALL
SELECT 'workout_exercise', e.id, w.name || ' / ' || e.exercise_name,
       a.kind, a.url, a.content, encode(sha256(a.content), 'hex')
FROM workout_exercises e JOIN workouts w ON w.id = e.workout_id
CROSS JOIN LATERAL (VALUES
    ('photo'::text, NULL::text, e.photo),
    ('video'::text, e.video_url, convert_to(e.video_url, 'UTF8'))
) a(kind, url, content) WHERE octet_length(a.content) > 0
UNION ALL
SELECT 'machine_type', id, name, 'image', image_url,
       convert_to(image_url, 'UTF8'), encode(sha256(convert_to(image_url, 'UTF8')), 'hex')
FROM machine_types WHERE length(image_url) > 0;


-- +goose Down
DROP VIEW IF EXISTS admin_media_inventory;
DROP FUNCTION IF EXISTS media_verified(text, uuid, text, bytea);
DROP TABLE IF EXISTS media_reviews;
