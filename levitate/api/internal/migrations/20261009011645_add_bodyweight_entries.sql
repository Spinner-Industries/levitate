-- +goose Up
-- ADR 031 Task 8: scale bodyweight logged over time. Each entry keeps the unit
-- it was entered in (the client's weight-unit preference at the time) so a
-- later preference change never rewrites history. Cascades with the user, so
-- account deletion removes every entry.
CREATE TABLE IF NOT EXISTS bodyweight_entries (
    id          UUID             PRIMARY KEY DEFAULT gen_random_uuid(),
    user_id     UUID             NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    measured_at TIMESTAMPTZ      NOT NULL DEFAULT now(),
    weight      DOUBLE PRECISION NOT NULL CHECK (weight > 0),
    unit        TEXT             NOT NULL CHECK (unit IN ('lb', 'kg')),
    created_at  TIMESTAMPTZ      NOT NULL DEFAULT now()
);

CREATE INDEX IF NOT EXISTS bodyweight_entries_user_measured_idx
    ON bodyweight_entries (user_id, measured_at DESC);

-- +goose Down
DROP TABLE IF EXISTS bodyweight_entries;
