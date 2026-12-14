-- +goose Up
-- Audit trail for admin actions on user accounts. Neither user column has a
-- foreign key: the acting admin may later be deleted, and a row recording a
-- deletion must outlive the user it deleted.
CREATE TABLE IF NOT EXISTS admin_user_actions (
    id             UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    actor_id       UUID,
    target_user_id UUID NOT NULL,
    target_email   TEXT NOT NULL,
    action         TEXT NOT NULL CHECK (action IN ('role_change', 'suspend', 'unsuspend', 'name_change', 'delete')),
    details        JSONB NOT NULL DEFAULT '{}',
    created_at     TIMESTAMPTZ NOT NULL DEFAULT now()
);
ALTER TABLE admin_user_actions OWNER TO app_migrate;
CREATE INDEX IF NOT EXISTS admin_user_actions_target_idx ON admin_user_actions (target_user_id, created_at DESC);

-- +goose Down
DROP TABLE IF EXISTS admin_user_actions;
