-- +goose Up
CREATE TABLE catalog_flags (
    id         UUID        PRIMARY KEY DEFAULT gen_random_uuid(),
    item_type  TEXT        NOT NULL CHECK (item_type IN ('movement', 'band_type', 'machine_type')),
    item_id    UUID        NOT NULL,
    flagged_by UUID        NOT NULL REFERENCES user_profiles(id) ON DELETE CASCADE,
    reason     TEXT        NOT NULL,
    status     TEXT        NOT NULL DEFAULT 'open' CHECK (status IN ('open', 'resolved')),
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE INDEX catalog_flags_item_idx   ON catalog_flags (item_type, item_id);
CREATE INDEX catalog_flags_status_idx ON catalog_flags (status);

-- +goose Down
DROP TABLE IF EXISTS catalog_flags;
