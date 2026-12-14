-- +goose Up

-- +goose StatementBegin
DO $$ BEGIN
    CREATE TYPE user_role AS ENUM ('user', 'admin');
EXCEPTION WHEN duplicate_object THEN NULL;
END $$;
-- +goose StatementEnd

ALTER TABLE user_profiles ADD COLUMN IF NOT EXISTS role user_role NOT NULL DEFAULT 'user';

-- +goose StatementBegin
DO $$ BEGIN
    UPDATE user_profiles SET role = 'admin' WHERE user_type = 'admin';
EXCEPTION WHEN undefined_column THEN NULL;
END $$;
-- +goose StatementEnd

CREATE TABLE IF NOT EXISTS user_entitlements (
    id         UUID        PRIMARY KEY DEFAULT gen_random_uuid(),
    user_id    UUID        NOT NULL REFERENCES user_profiles(id) ON DELETE CASCADE,
    axis       TEXT        NOT NULL,
    tier       TEXT        NOT NULL,
    expires_at TIMESTAMPTZ,
    source     TEXT        NOT NULL DEFAULT 'purchase',
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    UNIQUE (user_id, axis, source)
);

CREATE INDEX IF NOT EXISTS idx_user_entitlements_user_id_axis ON user_entitlements (user_id, axis);

-- Backfill entitlements for existing paid users before user_type is dropped.
-- +goose StatementBegin
DO $$ BEGIN
    INSERT INTO user_entitlements (user_id, axis, tier, source)
    SELECT id, 'features', 'plus', 'purchase' FROM user_profiles WHERE user_type = 'basic'
    ON CONFLICT (user_id, axis, source) DO NOTHING;

    INSERT INTO user_entitlements (user_id, axis, tier, source)
    SELECT id, 'ai', 'limited', 'purchase' FROM user_profiles WHERE user_type = 'basic'
    ON CONFLICT (user_id, axis, source) DO NOTHING;

    INSERT INTO user_entitlements (user_id, axis, tier, source)
    SELECT id, 'features', 'pro', 'purchase' FROM user_profiles WHERE user_type = 'pro'
    ON CONFLICT (user_id, axis, source) DO NOTHING;

    INSERT INTO user_entitlements (user_id, axis, tier, source)
    SELECT id, 'ai', 'full', 'purchase' FROM user_profiles WHERE user_type = 'pro'
    ON CONFLICT (user_id, axis, source) DO NOTHING;
EXCEPTION WHEN undefined_column THEN NULL;
END $$;
-- +goose StatementEnd

ALTER TABLE user_profiles DROP COLUMN IF EXISTS user_type;

DROP TYPE IF EXISTS user_type;

CREATE TABLE IF NOT EXISTS ai_usage (
    id            UUID          PRIMARY KEY DEFAULT gen_random_uuid(),
    user_id       UUID          NOT NULL REFERENCES user_profiles(id) ON DELETE CASCADE,
    month         DATE          NOT NULL,
    cost_usd      NUMERIC(10,6) NOT NULL DEFAULT 0,
    input_tokens  BIGINT        NOT NULL DEFAULT 0,
    output_tokens BIGINT        NOT NULL DEFAULT 0,
    updated_at    TIMESTAMPTZ   NOT NULL DEFAULT now(),
    UNIQUE (user_id, month)
);

-- +goose Down

DROP TABLE IF EXISTS ai_usage;

-- Recreate the original user_type ENUM and column (dropped in Up above).
-- +goose StatementBegin
DO $$ BEGIN
    CREATE TYPE user_type AS ENUM ('free', 'basic', 'pro', 'admin');
EXCEPTION WHEN duplicate_object THEN NULL;
END $$;
-- +goose StatementEnd

-- Existing rows start free; the original 'pro' default is restored below.
ALTER TABLE user_profiles ADD COLUMN IF NOT EXISTS user_type user_type NOT NULL DEFAULT 'free';

-- Map entitlements back to user_type before user_entitlements is dropped.
-- +goose StatementBegin
DO $$ BEGIN
    UPDATE user_profiles SET user_type = 'basic'
    WHERE id IN (SELECT user_id FROM user_entitlements
                 WHERE axis = 'features' AND tier = 'plus'
                   AND (expires_at IS NULL OR expires_at > now()));

    -- retire_pro_features_tier rewrites features/pro to plus and its Down
    -- does not undo that, so a Pro user is also recognised by ai/full.
    UPDATE user_profiles SET user_type = 'pro'
    WHERE id IN (SELECT user_id FROM user_entitlements
                 WHERE ((axis = 'features' AND tier = 'pro') OR (axis = 'ai' AND tier = 'full'))
                   AND (expires_at IS NULL OR expires_at > now()));
EXCEPTION WHEN undefined_table THEN NULL;
END $$;
-- +goose StatementEnd

-- +goose StatementBegin
DO $$ BEGIN
    UPDATE user_profiles SET user_type = 'admin' WHERE role = 'admin';
EXCEPTION WHEN undefined_column THEN NULL;
END $$;
-- +goose StatementEnd

ALTER TABLE user_profiles ALTER COLUMN user_type SET DEFAULT 'pro';

DROP TABLE IF EXISTS user_entitlements;

ALTER TABLE user_profiles DROP COLUMN IF EXISTS role;

DROP TYPE IF EXISTS user_role;
