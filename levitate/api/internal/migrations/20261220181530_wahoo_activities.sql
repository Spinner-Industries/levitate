-- +goose Up
-- Workouts imported from Wahoo are activities with source 'wahoo', and its
-- walks and hikes keep their sport: lookup rows the importer cannot run
-- without.
ALTER TABLE activities DROP CONSTRAINT IF EXISTS activities_source_check;
ALTER TABLE activities ADD CONSTRAINT activities_source_check
    CHECK (source IN ('manual', 'strava', 'mountain_project', 'wahoo'));

INSERT INTO sports (name, label, sort_order) VALUES
    ('walking', 'Walking', 21),
    ('hiking',  'Hiking',  22)
ON CONFLICT (name) DO NOTHING;

-- +goose Down
DELETE FROM activities WHERE source = 'wahoo';
ALTER TABLE activities DROP CONSTRAINT IF EXISTS activities_source_check;
ALTER TABLE activities ADD CONSTRAINT activities_source_check
    CHECK (source IN ('manual', 'strava', 'mountain_project'));
DELETE FROM sports WHERE name IN ('walking', 'hiking')
    AND NOT EXISTS (SELECT 1 FROM activities WHERE sport IN ('walking', 'hiking'));
