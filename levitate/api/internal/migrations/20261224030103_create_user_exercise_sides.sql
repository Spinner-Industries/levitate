-- +goose Up
-- How a user does an exercise when they changed its sides in a session: the
-- app starts their later sessions with it. An exercise is named as the
-- catalog tells them apart, by lowercased name and implement ('' for none).
CREATE TABLE IF NOT EXISTS user_exercise_sides (
    user_id         UUID        NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    exercise_name   TEXT        NOT NULL,
    resistance_type TEXT        NOT NULL DEFAULT '',
    weight_type     TEXT        NOT NULL DEFAULT '',
    laterality      TEXT        NOT NULL CHECK (laterality IN ('bilateral', 'unilateral', 'left', 'right')),
    updated_at      TIMESTAMPTZ NOT NULL DEFAULT now(),
    PRIMARY KEY (user_id, exercise_name, resistance_type, weight_type)
);

-- +goose Down
DROP TABLE IF EXISTS user_exercise_sides;
