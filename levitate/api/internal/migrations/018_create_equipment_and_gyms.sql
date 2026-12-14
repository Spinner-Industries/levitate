-- +goose Up
CREATE TABLE band_types (
    id               UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    company          TEXT NOT NULL,
    color            TEXT NOT NULL,
    resistance_level TEXT NOT NULL,
    swatch_hex       TEXT,
    is_custom        BOOL NOT NULL DEFAULT FALSE,
    catalog_status   TEXT NOT NULL DEFAULT 'approved',
    catalog_note     TEXT,
    created_by       UUID REFERENCES users(id) ON DELETE SET NULL,
    created_at       TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at       TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE TABLE machine_types (
    id             UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    name           TEXT NOT NULL,
    brand          TEXT,
    base_weight_kg INT,
    image_url      TEXT,
    notes          TEXT,
    is_custom      BOOL NOT NULL DEFAULT FALSE,
    catalog_status TEXT NOT NULL DEFAULT 'approved',
    catalog_note   TEXT,
    created_by     UUID REFERENCES users(id) ON DELETE SET NULL,
    created_at     TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at     TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE TABLE gyms (
    id         UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    name       TEXT NOT NULL,
    address    TEXT,
    notes      TEXT,
    user_id    UUID NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

-- +goose Down
DROP TABLE IF EXISTS gyms;
DROP TABLE IF EXISTS machine_types;
DROP TABLE IF EXISTS band_types;
