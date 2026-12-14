-- +goose Up
-- ADR 069 / #3199: this migration's rows (catalog, program, pose or account
-- data) are not part of the public tree. Its version and every schema
-- statement are unchanged; a fresh database gets the small test set in
-- internal/testset instead.

-- ADR 065 / #2873: the pose a row had before its 3D figure, so a Down can
-- put it back.
CREATE TABLE IF NOT EXISTS pose_3d_backup (
  kind           TEXT NOT NULL,
  id             UUID NOT NULL,
  pose           JSONB,
  generated_pose JSONB,
  pose_status    TEXT NOT NULL,
  PRIMARY KEY (kind, id)
);

-- +goose Down
DROP TABLE IF EXISTS pose_3d_backup;
