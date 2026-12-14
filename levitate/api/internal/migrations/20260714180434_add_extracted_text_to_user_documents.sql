-- +goose Up
ALTER TABLE user_documents ADD COLUMN IF NOT EXISTS extracted_text TEXT;

-- +goose Down
ALTER TABLE user_documents DROP COLUMN IF EXISTS extracted_text;
