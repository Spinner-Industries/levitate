-- +goose Up
-- ADR 069 / #3199: this migration's rows (catalog, program, pose or account
-- data) are not part of the public tree. Its version and every schema
-- statement are unchanged; a fresh database gets the small test set in
-- internal/testset instead.

-- +goose Down
