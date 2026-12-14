-- +goose Up
CREATE TABLE progressions (
    id                UUID        PRIMARY KEY DEFAULT gen_random_uuid(),
    name              TEXT        NOT NULL,
    description       TEXT,
    goal              TEXT,
    category          TEXT        NOT NULL DEFAULT 'other'
                                  CHECK (category IN ('upper body','lower body','full body','cardio','flexibility','other')),
    difficulty        TEXT        NOT NULL DEFAULT 'Beginner'
                                  CHECK (difficulty IN ('Beginner','Intermediate','Advanced')),
    total_weeks       INT         NOT NULL DEFAULT 4,
    workouts_per_week INT         NOT NULL DEFAULT 3,
    source            TEXT        NOT NULL DEFAULT 'custom'
                                  CHECK (source IN ('catalog','custom','professional')),
    structure         TEXT        NOT NULL DEFAULT '{}',
    icon              TEXT,
    is_marketplace    BOOLEAN     NOT NULL DEFAULT false,
    price             DOUBLE PRECISION NOT NULL DEFAULT 0,
    created_by        UUID        REFERENCES users(id) ON DELETE SET NULL,
    created_at        TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at        TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE INDEX progressions_created_by_idx ON progressions(created_by);

-- +goose Down
DROP TABLE progressions;
