-- +goose Up
-- #2559 (ADR 060): invite codes. Anyone with features >= plus can invite;
-- only an admin's invite carries grants, which redemption writes as
-- user_entitlements rows with source 'invite'. Redeeming also makes the
-- inviter and the invitee follow each other. Deleting an invite deletes its
-- redemptions but not the grants or follows they made.
CREATE TABLE IF NOT EXISTS invites (
    code       TEXT        PRIMARY KEY CHECK (code ~ '^[A-Z2-9]{8}$'),
    inviter_id UUID        NOT NULL REFERENCES user_profiles(id) ON DELETE CASCADE,
    grants     JSONB       NOT NULL DEFAULT '[]',
    max_uses   INT         NOT NULL DEFAULT 1 CHECK (max_uses >= 1),
    expires_at TIMESTAMPTZ NOT NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE INDEX IF NOT EXISTS invites_inviter_idx ON invites (inviter_id, created_at DESC);

CREATE TABLE IF NOT EXISTS invite_redemptions (
    id          UUID        PRIMARY KEY DEFAULT gen_random_uuid(),
    invite_code TEXT        NOT NULL REFERENCES invites(code) ON DELETE CASCADE,
    redeemer_id UUID        NOT NULL REFERENCES user_profiles(id) ON DELETE CASCADE,
    redeemed_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    UNIQUE (invite_code, redeemer_id)
);

CREATE INDEX IF NOT EXISTS invite_redemptions_redeemer_idx ON invite_redemptions (redeemer_id);

-- +goose Down
DROP TABLE IF EXISTS invite_redemptions;
DROP TABLE IF EXISTS invites;
