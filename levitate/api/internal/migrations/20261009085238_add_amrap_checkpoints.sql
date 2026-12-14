-- +goose Up
-- ADR 031 Task 13: fixed-load AMRAP checkpoints, kept apart from set_logs so a
-- checkpoint is never mistaken for (or averaged into) an ordinary set. One row
-- per checkpoint: scheduled, then completed with the reps achieved. Each slot
-- (lower, upper push, upper pull) holds its movement, load, equipment setting
-- and warm-up constant across checkpoints. warnings lists the standardisation
-- conditions the user acknowledged were not met; a non-empty list marks the
-- result as not comparable.
CREATE TABLE IF NOT EXISTS amrap_checkpoints (
    id                     UUID             PRIMARY KEY DEFAULT gen_random_uuid(),
    user_id                UUID             NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    slot                   TEXT             NOT NULL CHECK (slot IN ('lower', 'upper_push', 'upper_pull')),
    movement_name          TEXT             NOT NULL CHECK (BTRIM(movement_name) <> ''),
    load                   DOUBLE PRECISION NOT NULL CHECK (load > 0),
    load_unit              TEXT             NOT NULL CHECK (load_unit IN ('lb', 'kg')),
    equipment_setting      TEXT             NOT NULL DEFAULT '',
    warmup                 TEXT             NOT NULL DEFAULT '',
    scheduled_for          TIMESTAMPTZ      NOT NULL,
    status                 TEXT             NOT NULL DEFAULT 'scheduled' CHECK (status IN ('scheduled', 'completed')),
    performed_at           TIMESTAMPTZ,
    performed_local_minute SMALLINT         CHECK (performed_local_minute BETWEEN 0 AND 1439),
    reps                   INTEGER          CHECK (reps >= 0),
    warnings               TEXT[]           NOT NULL DEFAULT '{}',
    created_at             TIMESTAMPTZ      NOT NULL DEFAULT now(),
    CHECK (status = 'scheduled' OR (performed_at IS NOT NULL AND reps IS NOT NULL))
);

CREATE UNIQUE INDEX IF NOT EXISTS amrap_checkpoints_one_scheduled_per_slot
    ON amrap_checkpoints (user_id, slot) WHERE status = 'scheduled';

CREATE INDEX IF NOT EXISTS amrap_checkpoints_user_slot_idx
    ON amrap_checkpoints (user_id, slot, performed_at DESC);

-- +goose Down
DROP TABLE IF EXISTS amrap_checkpoints;
