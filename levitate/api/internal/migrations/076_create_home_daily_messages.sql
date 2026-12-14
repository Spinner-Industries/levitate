-- +goose Up
CREATE TABLE IF NOT EXISTS home_daily_messages (
    user_id    UUID        NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    date       DATE        NOT NULL,
    message    TEXT        NOT NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    PRIMARY KEY (user_id, date)
);

-- +goose Down
DROP TABLE IF EXISTS home_daily_messages;
