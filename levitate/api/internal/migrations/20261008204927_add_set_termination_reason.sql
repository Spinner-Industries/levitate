-- +goose Up
-- ADR 031 Task 6: why a set ended, so under-recovery, pain and running out of
-- time can be told apart. Nullable: older clients and sets with no prescription
-- record none, and nothing downstream requires it.
ALTER TABLE set_logs ADD COLUMN IF NOT EXISTS termination_reason TEXT
    CHECK (termination_reason IN ('hit_target','too_easy','form_breakdown','pain','out_of_time','equipment_unavailable'));

-- +goose Down
ALTER TABLE set_logs DROP COLUMN IF EXISTS termination_reason;
