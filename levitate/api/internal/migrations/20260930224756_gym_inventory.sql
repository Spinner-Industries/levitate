-- +goose Up

CREATE TABLE IF NOT EXISTS gym_inventory (
    id            UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    gym_id        UUID NOT NULL REFERENCES gyms(id) ON DELETE CASCADE,
    kind          TEXT NOT NULL CHECK (kind IN ('machine_type','band_type','equipment')),
    item_id       UUID NOT NULL,
    status        TEXT NOT NULL DEFAULT 'pending' CHECK (status IN ('pending','approved','rejected')),
    submitted_by  UUID REFERENCES users(id) ON DELETE SET NULL,
    reviewed_by   UUID REFERENCES users(id) ON DELETE SET NULL,
    created_at    TIMESTAMPTZ NOT NULL DEFAULT now(),
    UNIQUE (gym_id, kind, item_id)
);
ALTER TABLE gym_inventory OWNER TO app_migrate;

-- +goose Down

DROP TABLE IF EXISTS gym_inventory;
