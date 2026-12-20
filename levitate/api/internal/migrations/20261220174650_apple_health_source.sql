-- +goose Up
-- Apple Health as an activity source: the iOS app sends the workouts Health
-- has, from any app or watch. Wahoo is added to the same check now so its
-- integration does not need another migration rewriting it.
ALTER TABLE activities DROP CONSTRAINT IF EXISTS activities_source_check;
ALTER TABLE activities ADD CONSTRAINT activities_source_check
    CHECK (source IN ('manual', 'strava', 'mountain_project', 'apple_health', 'wahoo'));

-- Apple Health is a device source, not an OAuth one: its connection row has
-- no tokens, and only says the user's app sends Health workouts.
ALTER TABLE integration_connections DROP CONSTRAINT IF EXISTS integration_connections_provider_check;
ALTER TABLE integration_connections ADD CONSTRAINT integration_connections_provider_check
    CHECK (provider IN ('strava', 'google_calendar', 'apple_health', 'wahoo'));
ALTER TABLE integration_connections ALTER COLUMN access_token_encrypted DROP NOT NULL;

-- The commonest Health workouts, so they don't all land in 'other'. Lookup
-- rows the importers map to.
INSERT INTO sports (name, label, sort_order) VALUES
    ('walking', 'Walking', 21),
    ('hiking',  'Hiking',  22)
ON CONFLICT (name) DO NOTHING;

-- +goose Down
DELETE FROM sports WHERE name IN ('walking', 'hiking')
    AND NOT EXISTS (SELECT 1 FROM activities WHERE sport = sports.name);

DELETE FROM integration_connections WHERE access_token_encrypted IS NULL;
ALTER TABLE integration_connections ALTER COLUMN access_token_encrypted SET NOT NULL;
ALTER TABLE integration_connections DROP CONSTRAINT IF EXISTS integration_connections_provider_check;
ALTER TABLE integration_connections ADD CONSTRAINT integration_connections_provider_check
    CHECK (provider IN ('strava', 'google_calendar')) NOT VALID;

ALTER TABLE activities DROP CONSTRAINT IF EXISTS activities_source_check;
ALTER TABLE activities ADD CONSTRAINT activities_source_check
    CHECK (source IN ('manual', 'strava', 'mountain_project')) NOT VALID;
