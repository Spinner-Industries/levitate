-- +goose Up
-- #2364 (ADR 057): onboarding runs once after Terms; training_focus is one of
-- strength, hypertrophy, general, sport, validated by the handler.
ALTER TABLE user_profiles ADD COLUMN IF NOT EXISTS onboarding_completed_at TIMESTAMPTZ;
ALTER TABLE user_profiles ADD COLUMN IF NOT EXISTS training_focus TEXT;

-- The iOS gate (ProfileGateModel.requiresOnboarding) shows onboarding to every
-- account with terms_accepted_at set and onboarding_completed_at NULL. Without
-- a backfill that is every existing user: locked out of the tabs until they
-- finish or skip, offered a second program enrollment by the starter step,
-- and able to overwrite their training start date.
--
-- One-time grandfathering: accounts that accepted Terms before onboarding
-- existed are treated as onboarded, as of their acceptance. Bounded by this
-- migration's timestamp so a re-run can't mark a brand-new account onboarded.
-- Accounts that have not accepted Terms yet are left NULL and see onboarding
-- after they do.
UPDATE user_profiles
   SET onboarding_completed_at = terms_accepted_at
 WHERE onboarding_completed_at IS NULL
   AND terms_accepted_at IS NOT NULL
   AND terms_accepted_at < '2026-11-01 20:16:54+00';

-- +goose Down
ALTER TABLE user_profiles DROP COLUMN IF EXISTS training_focus;
ALTER TABLE user_profiles DROP COLUMN IF EXISTS onboarding_completed_at;
