-- +goose Up
-- #2565 (ADR 060): a workout sent from one user to another, who accepts it
-- (a copy lands in their routines) or dismisses it. The share points at the
-- version that was sent; deleting the workout deletes the share. Only one
-- share of a workout between the same two people is pending at a time.
CREATE TABLE IF NOT EXISTS workout_shares (
    id                  UUID        PRIMARY KEY DEFAULT gen_random_uuid(),
    workout_id          UUID        NOT NULL REFERENCES workouts(id) ON DELETE CASCADE,
    from_user_id        UUID        NOT NULL REFERENCES user_profiles(id) ON DELETE CASCADE,
    to_user_id          UUID        NOT NULL REFERENCES user_profiles(id) ON DELETE CASCADE,
    message             TEXT,
    status              TEXT        NOT NULL DEFAULT 'pending' CHECK (status IN ('pending', 'accepted', 'dismissed')),
    accepted_workout_id UUID        REFERENCES workouts(id) ON DELETE SET NULL,
    created_at          TIMESTAMPTZ NOT NULL DEFAULT now(),
    responded_at        TIMESTAMPTZ,
    CHECK (from_user_id <> to_user_id)
);

CREATE UNIQUE INDEX IF NOT EXISTS workout_shares_pending_idx ON workout_shares (workout_id, from_user_id, to_user_id)
    WHERE status = 'pending';
CREATE INDEX IF NOT EXISTS workout_shares_inbox_idx ON workout_shares (to_user_id, created_at DESC) WHERE status = 'pending';

-- The public share-card page (/w/<post id>) shows a post's summary only when
-- its author has turned this on. Off by default.
ALTER TABLE user_profiles ADD COLUMN IF NOT EXISTS public_cards BOOLEAN NOT NULL DEFAULT false;

-- +goose Down
ALTER TABLE user_profiles DROP COLUMN IF EXISTS public_cards;
DROP TABLE IF EXISTS workout_shares;
