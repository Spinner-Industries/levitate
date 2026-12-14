-- +goose Up
CREATE TABLE IF NOT EXISTS coach_messages (
    id              UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    relationship_id UUID NOT NULL REFERENCES coach_client_relationships(id) ON DELETE CASCADE,
    sender_id       UUID NOT NULL REFERENCES user_profiles(id) ON DELETE CASCADE,
    body            TEXT NOT NULL CHECK (length(btrim(body)) > 0),
    created_at      TIMESTAMPTZ NOT NULL DEFAULT now(),
    read_at         TIMESTAMPTZ
);

CREATE INDEX IF NOT EXISTS idx_coach_messages_conversation
    ON coach_messages (relationship_id, created_at DESC, id DESC);

CREATE INDEX IF NOT EXISTS idx_coach_messages_unread
    ON coach_messages (relationship_id, sender_id)
    WHERE read_at IS NULL;

-- +goose Down
DROP TABLE IF EXISTS coach_messages;
