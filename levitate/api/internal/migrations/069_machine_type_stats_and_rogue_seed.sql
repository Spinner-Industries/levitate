-- +goose Up
-- ADR 069 / #3199: this migration's rows (catalog, program, pose or account
-- data) are not part of the public tree. Its version and every schema
-- statement are unchanged; a fresh database gets the small test set in
-- internal/testset instead.

ALTER TABLE machine_types
    ADD COLUMN IF NOT EXISTS machine_category    TEXT,
    ADD COLUMN IF NOT EXISTS weight_stack_kg     INT,
    ADD COLUMN IF NOT EXISTS min_weight_kg       INT,
    ADD COLUMN IF NOT EXISTS max_weight_kg       INT,
    ADD COLUMN IF NOT EXISTS weight_increment_kg NUMERIC(5,2);

-- +goose Down
ALTER TABLE machine_types
    DROP COLUMN IF EXISTS machine_category,
    DROP COLUMN IF EXISTS weight_stack_kg,
    DROP COLUMN IF EXISTS min_weight_kg,
    DROP COLUMN IF EXISTS max_weight_kg,
    DROP COLUMN IF EXISTS weight_increment_kg;
