-- +goose Up
CREATE TABLE user_documents (
    id           UUID        PRIMARY KEY DEFAULT gen_random_uuid(),
    user_id      UUID        NOT NULL REFERENCES user_profiles(id) ON DELETE CASCADE,
    name         TEXT        NOT NULL,
    file_name    TEXT        NOT NULL,
    content_type TEXT        NOT NULL,
    data         BYTEA       NOT NULL,
    size         BIGINT      NOT NULL,
    created_at   TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE INDEX user_documents_user_id_idx ON user_documents (user_id);

-- +goose Down
DROP TABLE IF EXISTS user_documents;
