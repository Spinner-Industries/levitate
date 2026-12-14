-- +goose Up
CREATE TABLE movements (
    id              UUID        PRIMARY KEY DEFAULT gen_random_uuid(),
    name            TEXT        NOT NULL,
    category        TEXT        NOT NULL DEFAULT '',
    muscle_targeted TEXT[]      NOT NULL DEFAULT '{}',
    icon            TEXT        NOT NULL DEFAULT 'figure.strengthtraining.traditional',
    video_url       TEXT,
    notes           TEXT,
    is_custom       BOOLEAN     NOT NULL DEFAULT false,
    catalog_status  TEXT        NOT NULL DEFAULT 'approved'
                                CHECK (catalog_status IN ('private','pending','approved','rejected')),
    catalog_note    TEXT,
    created_by      UUID        REFERENCES users(id) ON DELETE SET NULL,
    created_at      TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at      TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE INDEX movements_catalog_status_idx ON movements(catalog_status);
CREATE INDEX movements_category_idx ON movements(category);

-- +goose Down
DROP TABLE movements;
