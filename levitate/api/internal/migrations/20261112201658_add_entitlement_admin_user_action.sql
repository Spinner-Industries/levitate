-- +goose Up
-- Admin entitlement grants and revocations are audited like the other admin
-- actions on a user (ADR 060, #2543).
ALTER TABLE admin_user_actions DROP CONSTRAINT IF EXISTS admin_user_actions_action_check;
-- +goose StatementBegin
DO $$
BEGIN
    IF NOT EXISTS (
        SELECT 1 FROM pg_constraint
        WHERE conrelid = 'admin_user_actions'::regclass
          AND conname = 'admin_user_actions_action_check'
    ) THEN
        ALTER TABLE admin_user_actions ADD CONSTRAINT admin_user_actions_action_check
            CHECK (action IN ('role_change', 'suspend', 'unsuspend', 'name_change', 'delete', 'entitlement'));
    END IF;
END $$;
-- +goose StatementEnd

-- +goose Down
DELETE FROM admin_user_actions WHERE action = 'entitlement';
ALTER TABLE admin_user_actions DROP CONSTRAINT IF EXISTS admin_user_actions_action_check;
-- +goose StatementBegin
DO $$
BEGIN
    IF NOT EXISTS (
        SELECT 1 FROM pg_constraint
        WHERE conrelid = 'admin_user_actions'::regclass
          AND conname = 'admin_user_actions_action_check'
    ) THEN
        ALTER TABLE admin_user_actions ADD CONSTRAINT admin_user_actions_action_check
            CHECK (action IN ('role_change', 'suspend', 'unsuspend', 'name_change', 'delete'));
    END IF;
END $$;
-- +goose StatementEnd
