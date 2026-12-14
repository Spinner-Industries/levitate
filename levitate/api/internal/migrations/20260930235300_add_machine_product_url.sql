-- +goose Up
-- ADR 069 / #3199: this migration's rows (catalog, program, pose or account
-- data) are not part of the public tree. Its version and every schema
-- statement are unchanged; a fresh database gets the small test set in
-- internal/testset instead.

-- Manufacturer product page for each machine, so users can identify it. A link
-- out rather than an image: manufacturer photos are third-party content, and
-- the media review only verifies media the owner created.
ALTER TABLE machine_types ADD COLUMN IF NOT EXISTS product_url TEXT;

-- +goose Down
ALTER TABLE machine_types DROP COLUMN IF EXISTS product_url;
