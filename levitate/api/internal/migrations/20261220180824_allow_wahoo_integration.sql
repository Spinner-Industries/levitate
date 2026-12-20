-- +goose Up
-- Wahoo is a provider a user can connect, as Strava and Google Calendar are.
ALTER TABLE integration_connections DROP CONSTRAINT IF EXISTS integration_connections_provider_check;
ALTER TABLE integration_connections ADD CONSTRAINT integration_connections_provider_check
    CHECK (provider IN ('strava', 'google_calendar', 'wahoo'));

-- +goose Down
DELETE FROM integration_connections WHERE provider = 'wahoo';
ALTER TABLE integration_connections DROP CONSTRAINT IF EXISTS integration_connections_provider_check;
ALTER TABLE integration_connections ADD CONSTRAINT integration_connections_provider_check
    CHECK (provider IN ('strava', 'google_calendar'));
