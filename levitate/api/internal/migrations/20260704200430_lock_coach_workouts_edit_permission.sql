-- +goose Up
-- Coach-assigned workouts (created by the trainer bot and scheduled for a
-- client) were imported with the API default edit_permission='full', which let
-- the client edit/reorder/delete a workout they don't own. Lock every version
-- of every trainer-bot-owned workout to 'skipOnly' so the client can only
-- log/skip during a session. The importer now sets this at create time; this
-- backfills workouts imported before that change.
--
-- Trainer bot user id: 00000000-0000-0000-0099-000000000000 (see migration 081).
-- Plain UPDATE guarded by the current value is idempotent.
UPDATE workouts
   SET edit_permission = 'skipOnly',
       updated_at      = now()
 WHERE created_by = '00000000-0000-0000-0099-000000000000'
   AND edit_permission <> 'skipOnly';

-- +goose Down
UPDATE workouts
   SET edit_permission = 'full'
 WHERE created_by = '00000000-0000-0000-0099-000000000000'
   AND edit_permission = 'skipOnly';
