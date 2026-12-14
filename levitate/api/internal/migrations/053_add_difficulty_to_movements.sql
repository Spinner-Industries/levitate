-- +goose Up
ALTER TABLE movements
    ADD COLUMN IF NOT EXISTS difficulty TEXT
        CHECK (difficulty IN ('beginner', 'intermediate', 'advanced'));

-- +goose Down
ALTER TABLE movements DROP COLUMN IF EXISTS difficulty;
