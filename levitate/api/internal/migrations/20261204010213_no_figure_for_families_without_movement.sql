-- +goose Up
-- #3156: a catalog family with no movement (or only a deleted one) and no
-- figure of its own has nothing to inherit, so it shows no figure. The review
-- (#3140) worked from a catalog export that lists families only under their
-- movements, so these ("Rest and Reflect") were never in it and stayed
-- Generated. Give them the status that says what they show: none.
-- generated_pose is kept, as for a reviewed none (#3134).
UPDATE exercise_families f
SET pose_status = 'none', updated_at = now()
WHERE f.pose IS NULL AND f.pose_status = 'generated'
  AND f.is_custom = false AND f.deleted_at IS NULL
  AND NOT EXISTS (SELECT 1 FROM movements m WHERE m.id = f.movement_id AND m.deleted_at IS NULL);

-- +goose Down
-- The status stays: like the review's migrations, this records a verdict, not
-- a schema change. The pose editor changes any one of them.
