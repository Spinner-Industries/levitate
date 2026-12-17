-- +goose Up
-- A provider's webhook names the account on its side, not the user: this
-- finds the connections it is for.
CREATE INDEX IF NOT EXISTS integration_connections_provider_account
    ON integration_connections (provider, external_account_id);

-- +goose Down
DROP INDEX IF EXISTS integration_connections_provider_account;
