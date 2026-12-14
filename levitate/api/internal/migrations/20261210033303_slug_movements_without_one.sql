-- +goose Up
-- #3444: a movement inserted without a slug (the ADR 041 pattern movements,
-- the test set) had no detail page, so /movements drew it as a dead card.
-- Derive a slug from the name the way 052 and the API's toSlug/reserveSlug
-- do: the base, else base-2, base-3, … for the first one free.
-- +goose StatementBegin
CREATE OR REPLACE FUNCTION movement_slug(movement_name text, movement_id uuid)
RETURNS text LANGUAGE plpgsql AS $$
DECLARE
    base text := regexp_replace(
        regexp_replace(lower(trim(movement_name)), '[^a-z0-9]+', '-', 'g'),
        '^-+|-+$', '', 'g');
    candidate text;
    counter int := 2;
BEGIN
    IF base = '' THEN
        base := movement_id::text;
    END IF;
    candidate := base;
    WHILE EXISTS (SELECT 1 FROM movements WHERE slug = candidate) LOOP
        candidate := base || '-' || counter;
        counter := counter + 1;
    END LOOP;
    RETURN candidate;
END $$;
-- +goose StatementEnd

-- +goose StatementBegin
CREATE OR REPLACE FUNCTION movements_fill_slug()
RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
    IF NEW.slug IS NULL THEN
        NEW.slug := movement_slug(NEW.name, NEW.id);
    END IF;
    RETURN NEW;
END $$;
-- +goose StatementEnd

DROP TRIGGER IF EXISTS movements_fill_slug ON movements;
CREATE TRIGGER movements_fill_slug BEFORE INSERT ON movements
    FOR EACH ROW EXECUTE FUNCTION movements_fill_slug();

-- One row at a time, oldest first, so each sees the slugs given before it.
-- +goose StatementBegin
DO $$
DECLARE
    m record;
BEGIN
    FOR m IN SELECT id, name FROM movements WHERE slug IS NULL ORDER BY created_at, id LOOP
        UPDATE movements SET slug = movement_slug(m.name, m.id) WHERE id = m.id;
    END LOOP;
END $$;
-- +goose StatementEnd

-- +goose Down
DROP TRIGGER IF EXISTS movements_fill_slug ON movements;
DROP FUNCTION IF EXISTS movements_fill_slug();
DROP FUNCTION IF EXISTS movement_slug(text, uuid);
