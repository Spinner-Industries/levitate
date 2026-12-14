-- +goose Up
CREATE TABLE injuries (
    id          UUID        PRIMARY KEY DEFAULT gen_random_uuid(),
    user_id     UUID        NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    name        TEXT        NOT NULL,
    body_part   TEXT        NOT NULL,
    injury_type TEXT        NOT NULL,
    notes       TEXT        NOT NULL DEFAULT '',
    created_at  TIMESTAMPTZ DEFAULT now()
);

CREATE INDEX injuries_user_idx ON injuries (user_id);

CREATE TABLE exercise_pain_logs (
    id             UUID        PRIMARY KEY DEFAULT gen_random_uuid(),
    user_id        UUID        NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    injury_id      UUID        NOT NULL REFERENCES injuries(id) ON DELETE CASCADE,
    exercise_id    UUID        NOT NULL REFERENCES exercises(id) ON DELETE CASCADE,
    workout_log_id UUID        REFERENCES workout_logs(id) ON DELETE SET NULL,
    pain_level     INT         NOT NULL CHECK (pain_level BETWEEN 1 AND 10),
    notes          TEXT        NOT NULL DEFAULT '',
    logged_at      TIMESTAMPTZ DEFAULT now()
);

CREATE INDEX exercise_pain_logs_user_injury_idx   ON exercise_pain_logs (user_id, injury_id);
CREATE INDEX exercise_pain_logs_user_exercise_idx ON exercise_pain_logs (user_id, exercise_id);

-- +goose Down
DROP TABLE IF EXISTS exercise_pain_logs;
DROP TABLE IF EXISTS injuries;
