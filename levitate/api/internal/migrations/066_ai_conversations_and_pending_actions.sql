-- +goose Up
CREATE TABLE ai_conversations (
    id         UUID        PRIMARY KEY DEFAULT gen_random_uuid(),
    user_id    UUID        NOT NULL UNIQUE REFERENCES users(id) ON DELETE CASCADE,
    messages   JSONB       NOT NULL DEFAULT '[]',
    created_at TIMESTAMPTZ DEFAULT now(),
    updated_at TIMESTAMPTZ DEFAULT now()
);

CREATE INDEX ai_conversations_user_idx ON ai_conversations (user_id);

CREATE TABLE ai_pending_actions (
    id          UUID        PRIMARY KEY DEFAULT gen_random_uuid(),
    user_id     UUID        NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    action_type TEXT        NOT NULL,
    action_data JSONB       NOT NULL,
    description TEXT        NOT NULL,
    status      TEXT        NOT NULL DEFAULT 'pending',
    created_at  TIMESTAMPTZ DEFAULT now(),
    expires_at  TIMESTAMPTZ DEFAULT now() + interval '10 minutes'
);

CREATE INDEX ai_pending_actions_user_status_idx ON ai_pending_actions (user_id, status);

-- +goose Down
DROP TABLE IF EXISTS ai_pending_actions;
DROP TABLE IF EXISTS ai_conversations;
