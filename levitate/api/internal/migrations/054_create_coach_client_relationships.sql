-- +goose Up
CREATE TABLE IF NOT EXISTS coach_client_relationships (
    id             UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    coach_user_id  UUID NOT NULL REFERENCES user_profiles(id) ON DELETE CASCADE,
    client_user_id UUID NOT NULL REFERENCES user_profiles(id) ON DELETE CASCADE,
    status         TEXT NOT NULL DEFAULT 'pending',
    invited_at     TIMESTAMPTZ NOT NULL DEFAULT now(),
    accepted_at    TIMESTAMPTZ,
    updated_at     TIMESTAMPTZ NOT NULL DEFAULT now(),
    UNIQUE (coach_user_id, client_user_id)
);

-- +goose Down
DROP TABLE IF EXISTS coach_client_relationships;
