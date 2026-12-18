-- +goose Up
-- The sport an imported activity gets when no listed sport is near it (a
-- Strava walk, a hike), so nothing is dropped on import. A lookup row the
-- importer cannot run without.
INSERT INTO sports (name, label, sort_order) VALUES ('other', 'Other', 99) ON CONFLICT (name) DO NOTHING;

-- +goose Down
DELETE FROM sports WHERE name = 'other' AND NOT EXISTS (SELECT 1 FROM activities WHERE sport = 'other');
