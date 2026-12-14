-- +goose Up
-- #3134: a reviewer can say a movement or family has no honest figure. 'none'
-- serves no pose, and a family with it does not inherit its movement's. The
-- pose is cleared (generated_pose kept, for "revert to generated"), and the
-- second check holds that, so resolution only has to read pose.
ALTER TABLE movements DROP CONSTRAINT IF EXISTS movements_pose_status_check;
ALTER TABLE movements ADD CONSTRAINT movements_pose_status_check
    CHECK (pose_status IN ('generated', 'reviewed', 'none'));
ALTER TABLE movements DROP CONSTRAINT IF EXISTS movements_pose_none_check;
ALTER TABLE movements ADD CONSTRAINT movements_pose_none_check
    CHECK (pose_status <> 'none' OR pose IS NULL);
ALTER TABLE exercise_families DROP CONSTRAINT IF EXISTS exercise_families_pose_status_check;
ALTER TABLE exercise_families ADD CONSTRAINT exercise_families_pose_status_check
    CHECK (pose_status IN ('generated', 'reviewed', 'none'));
ALTER TABLE exercise_families DROP CONSTRAINT IF EXISTS exercise_families_pose_none_check;
ALTER TABLE exercise_families ADD CONSTRAINT exercise_families_pose_none_check
    CHECK (pose_status <> 'none' OR pose IS NULL);

-- +goose Down
UPDATE movements SET pose = generated_pose, pose_status = 'generated' WHERE pose_status = 'none';
UPDATE exercise_families SET pose = generated_pose, pose_status = 'generated' WHERE pose_status = 'none';
ALTER TABLE exercise_families DROP CONSTRAINT IF EXISTS exercise_families_pose_none_check;
ALTER TABLE exercise_families DROP CONSTRAINT IF EXISTS exercise_families_pose_status_check;
ALTER TABLE exercise_families ADD CONSTRAINT exercise_families_pose_status_check
    CHECK (pose_status IN ('generated', 'reviewed'));
ALTER TABLE movements DROP CONSTRAINT IF EXISTS movements_pose_none_check;
ALTER TABLE movements DROP CONSTRAINT IF EXISTS movements_pose_status_check;
ALTER TABLE movements ADD CONSTRAINT movements_pose_status_check
    CHECK (pose_status IN ('generated', 'reviewed'));
