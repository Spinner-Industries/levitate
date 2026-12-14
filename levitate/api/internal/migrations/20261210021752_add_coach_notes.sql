-- +goose Up
-- Coach notes (ADR 071): what the coach keeps across conversations. A memory
-- is a durable fact, a thread is something waiting on the owner or the coach
-- (open until resolved, with an optional outcome), and a summary is what one
-- conversation covered. Caps per user (200 memories, 50 open threads, 100
-- summaries) are enforced by the API. Rows go with the user's account.
CREATE TABLE IF NOT EXISTS coach_notes (
    id          UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    user_id     UUID NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    kind        TEXT NOT NULL CHECK (kind IN ('memory', 'thread', 'summary')),
    body        TEXT NOT NULL CHECK (char_length(body) BETWEEN 1 AND 2000),
    status      TEXT NOT NULL DEFAULT 'open' CHECK (status IN ('open', 'resolved')),
    outcome     TEXT CHECK (char_length(outcome) <= 500),
    source      TEXT NOT NULL DEFAULT 'mcp' CHECK (source IN ('mcp', 'app')),
    created_at  TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at  TIMESTAMPTZ NOT NULL DEFAULT now(),
    resolved_at TIMESTAMPTZ,
    CHECK (status = 'open' OR kind = 'thread')
);

CREATE INDEX IF NOT EXISTS coach_notes_user_kind_status_idx
    ON coach_notes (user_id, kind, status, updated_at DESC);

-- +goose Down
DROP TABLE IF EXISTS coach_notes;
