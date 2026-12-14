-- +goose Up
-- ADR 031 Task 10. The kind of set each logged set was, snapshotted at log time
-- like the target columns: prescriptions are rewritten in place, so a join back
-- would rewrite history. The prescription vocabulary (warmup, working, amrap,
-- max_unbroken) plus cooldown, for any set logged in a cooldown section.
-- Nullable and not backfilled: existing rows, free-form sets and older clients
-- have none, which e1RM qualification reads as the prescription default, working.
ALTER TABLE set_logs ADD COLUMN IF NOT EXISTS set_type TEXT
    CHECK (set_type IN ('warmup', 'working', 'amrap', 'max_unbroken', 'cooldown'));

-- +goose Down
ALTER TABLE set_logs DROP COLUMN IF EXISTS set_type;
