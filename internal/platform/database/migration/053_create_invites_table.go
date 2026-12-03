package migration

import (
	"gorm.io/gorm"
)

func CreateInvitesTable(db *gorm.DB) error {
	sql := `
-- CREATE TABLE
CREATE TABLE IF NOT EXISTS invites (
    invite_id           BIGSERIAL PRIMARY KEY,
    invite_uuid         UUID NOT NULL UNIQUE,
    tenant_id           BIGINT NOT NULL,
    client_id           BIGINT NOT NULL,
    registration_flow_id BIGINT,               -- FK cluster
    invited_by_user_id  BIGINT,                -- the human who invited (displayed to the recipient)
    invited_email       VARCHAR(255) NOT NULL,
    -- Set on a tenant-membership invite (MTN-006): accepting it makes the new
    -- account a member of the invite's tenant with this role.
    member_role         VARCHAR(20),
    invite_token        VARCHAR(512) NOT NULL UNIQUE,
    callback_url        VARCHAR(2048),
    status              VARCHAR(20) NOT NULL DEFAULT 'pending',
    expires_at          TIMESTAMPTZ,
    used_at             TIMESTAMPTZ,
    created_by          BIGINT,                -- system actor (may differ from invited_by_user_id)
    updated_by          BIGINT,
    created_at          TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at          TIMESTAMPTZ NOT NULL DEFAULT now(),
    deleted_at          TIMESTAMPTZ
);

-- ADD CONSTRAINTS
DO $$
BEGIN
    IF NOT EXISTS (
        SELECT 1 FROM pg_constraint WHERE conname = 'fk_invites_tenant_id'
    ) THEN
        ALTER TABLE invites
            ADD CONSTRAINT fk_invites_tenant_id FOREIGN KEY (tenant_id)
            REFERENCES tenants(tenant_id) ON DELETE CASCADE;
    END IF;

    IF NOT EXISTS (
        SELECT 1 FROM pg_constraint WHERE conname = 'fk_invites_client_id'
    ) THEN
        ALTER TABLE invites
            ADD CONSTRAINT fk_invites_client_id FOREIGN KEY (tenant_id, client_id)
            REFERENCES clients(tenant_id, client_id) ON DELETE CASCADE;
    END IF;

    IF NOT EXISTS (
        SELECT 1 FROM pg_constraint WHERE conname = 'fk_invites_registration_flow_id'
    ) THEN
        ALTER TABLE invites
            ADD CONSTRAINT fk_invites_registration_flow_id FOREIGN KEY (tenant_id, registration_flow_id)
            REFERENCES registration_flows(tenant_id, registration_flow_id) ON DELETE SET NULL (registration_flow_id);
    END IF;

    IF NOT EXISTS (
        SELECT 1 FROM pg_constraint WHERE conname = 'fk_invites_invited_by_user_id'
    ) THEN
        ALTER TABLE invites
            ADD CONSTRAINT fk_invites_invited_by_user_id FOREIGN KEY (invited_by_user_id)
            REFERENCES users(user_id) ON DELETE SET NULL;
    END IF;

    IF NOT EXISTS (
        SELECT 1 FROM pg_constraint WHERE conname = 'fk_invites_created_by'
    ) THEN
        ALTER TABLE invites
            ADD CONSTRAINT fk_invites_created_by FOREIGN KEY (created_by)
            REFERENCES users(user_id) ON DELETE SET NULL;
    END IF;

    IF NOT EXISTS (
        SELECT 1 FROM pg_constraint WHERE conname = 'fk_invites_updated_by'
    ) THEN
        ALTER TABLE invites
            ADD CONSTRAINT fk_invites_updated_by FOREIGN KEY (updated_by)
            REFERENCES users(user_id) ON DELETE SET NULL;
    END IF;

    IF NOT EXISTS (
        SELECT 1 FROM pg_constraint WHERE conname = 'chk_invites_status'
    ) THEN
        ALTER TABLE invites
            ADD CONSTRAINT chk_invites_status
            CHECK (status IN ('pending', 'accepted', 'expired', 'revoked'));
    END IF;

    IF NOT EXISTS (
        SELECT 1 FROM pg_constraint WHERE conname = 'chk_invites_member_role'
    ) THEN
        ALTER TABLE invites
            ADD CONSTRAINT chk_invites_member_role
            CHECK (member_role IS NULL OR member_role IN ('owner', 'admin', 'member'));
    END IF;
END$$;

-- ADD INDEXES
CREATE INDEX IF NOT EXISTS idx_invites_tenant_id ON invites (tenant_id);
CREATE INDEX IF NOT EXISTS idx_invites_client_id ON invites (client_id);
CREATE INDEX IF NOT EXISTS idx_invites_registration_flow_id ON invites (registration_flow_id);
CREATE INDEX IF NOT EXISTS idx_invites_tenant_email ON invites (tenant_id, invited_email) WHERE deleted_at IS NULL;
CREATE INDEX IF NOT EXISTS idx_invites_invited_by_user_id ON invites (invited_by_user_id);
CREATE INDEX IF NOT EXISTS idx_invites_created_at ON invites (created_at);

-- DAT-015: every foreign key leads an index, so a parent delete's
-- CASCADE / SET NULL / RESTRICT check is an index lookup, not a scan.
CREATE INDEX IF NOT EXISTS idx_invites_created_by_fk ON invites (created_by) WHERE created_by IS NOT NULL;
CREATE INDEX IF NOT EXISTS idx_invites_updated_by_fk ON invites (updated_by) WHERE updated_by IS NOT NULL;
`
	return db.Exec(sql).Error
}
