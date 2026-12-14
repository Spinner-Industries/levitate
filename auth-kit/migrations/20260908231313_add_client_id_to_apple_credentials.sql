-- +goose Up
-- Apple refresh tokens are only revocable by the client that obtained them, so
-- each credential records its client (the iOS bundle ID or the web Services ID).
-- Making (user_id, client_id) the key also means signing in on the web keeps the
-- iOS credential instead of overwriting it.
--
-- Rows predating this column were necessarily created by the native iOS client;
-- they land on the '' sentinel and the API backfills the real client ID at
-- startup from APPLE_CLIENT_ID (BackfillAppleCredentialClientIDs).
ALTER TABLE apple_credentials ADD COLUMN IF NOT EXISTS client_id TEXT NOT NULL DEFAULT '';

-- +goose StatementBegin
DO $$
BEGIN
    IF EXISTS (
        SELECT 1 FROM pg_constraint
        WHERE conname = 'apple_credentials_pkey'
          AND conrelid = 'apple_credentials'::regclass
          AND array_length(conkey, 1) = 1
    ) THEN
        ALTER TABLE apple_credentials DROP CONSTRAINT apple_credentials_pkey;
        ALTER TABLE apple_credentials ADD CONSTRAINT apple_credentials_pkey PRIMARY KEY (user_id, client_id);
    END IF;
END $$;
-- +goose StatementEnd

-- +goose Down
-- +goose StatementBegin
DO $$
BEGIN
    IF EXISTS (
        SELECT 1 FROM pg_constraint
        WHERE conname = 'apple_credentials_pkey'
          AND conrelid = 'apple_credentials'::regclass
          AND array_length(conkey, 1) = 2
    ) THEN
        DELETE FROM apple_credentials outdated
        WHERE outdated.ctid <> (
            SELECT newest.ctid FROM apple_credentials newest
            WHERE newest.user_id = outdated.user_id
            ORDER BY newest.updated_at DESC, newest.ctid DESC
            LIMIT 1
        );
        ALTER TABLE apple_credentials DROP CONSTRAINT apple_credentials_pkey;
        ALTER TABLE apple_credentials ADD CONSTRAINT apple_credentials_pkey PRIMARY KEY (user_id);
    END IF;
END $$;
-- +goose StatementEnd

ALTER TABLE apple_credentials DROP COLUMN IF EXISTS client_id;
