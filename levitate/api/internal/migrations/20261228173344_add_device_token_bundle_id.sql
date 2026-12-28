-- +goose Up
-- The bundle identifier of the app a device token was registered from, as the
-- client gave it: the push worker uses it as the APNs topic only when the
-- deployment allows it. NULL for a token registered without one.
ALTER TABLE device_tokens ADD COLUMN IF NOT EXISTS bundle_id TEXT;

-- +goose Down
ALTER TABLE device_tokens DROP COLUMN IF EXISTS bundle_id;
