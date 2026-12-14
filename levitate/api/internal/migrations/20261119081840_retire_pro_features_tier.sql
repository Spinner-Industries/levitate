-- +goose Up
-- #2681 (ADR 064): the pro features tier is retired; its rows become plus.
-- Each (user, axis, source) has one row, so no plus row is displaced.
UPDATE user_entitlements SET tier = 'plus', updated_at = now()
WHERE axis = 'features' AND tier = 'pro';

-- +goose Down
-- Which plus rows were pro is not recorded; the ranking reads pro as plus
-- anyway, so there is nothing to undo.
SELECT 1;
