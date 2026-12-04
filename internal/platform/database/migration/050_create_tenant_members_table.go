package migration

import (
	"gorm.io/gorm"
)

func CreateTenantMembersTable(db *gorm.DB) error {
	sql := `
-- CREATE TABLE
CREATE TABLE IF NOT EXISTS tenant_members (
    tenant_member_id   BIGSERIAL PRIMARY KEY,
    tenant_member_uuid UUID NOT NULL UNIQUE,
    tenant_id          BIGINT NOT NULL,
    user_id            BIGINT NOT NULL,
    role               VARCHAR(32) NOT NULL DEFAULT 'member',
    created_by         BIGINT,
    updated_by         BIGINT,
    created_at         TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at         TIMESTAMPTZ NOT NULL DEFAULT now(),
    deleted_at         TIMESTAMPTZ
);

-- ADD CONSTRAINTS (safe)
DO $$
BEGIN
    IF NOT EXISTS (
        SELECT 1 FROM pg_constraint WHERE conname = 'chk_tenant_members_role'
    ) THEN
        ALTER TABLE tenant_members
            ADD CONSTRAINT chk_tenant_members_role
            CHECK (role IN ('owner', 'admin', 'member'));
    END IF;

    IF NOT EXISTS (
        SELECT 1 FROM pg_constraint WHERE conname = 'fk_tenant_members_tenant_id'
    ) THEN
        ALTER TABLE tenant_members
            ADD CONSTRAINT fk_tenant_members_tenant_id FOREIGN KEY (tenant_id)
            REFERENCES tenants(tenant_id) ON DELETE CASCADE;
    END IF;

    -- A member is an account of the tenant it belongs to (MTN-006): the
    -- composite key rejects a membership row pointing at another tenant's user.
    IF NOT EXISTS (
        SELECT 1 FROM pg_constraint WHERE conname = 'fk_tenant_members_user_id'
    ) THEN
        ALTER TABLE tenant_members
            ADD CONSTRAINT fk_tenant_members_user_id FOREIGN KEY (tenant_id, user_id)
            REFERENCES users(tenant_id, user_id) ON DELETE CASCADE;
    END IF;

    IF NOT EXISTS (
        SELECT 1 FROM pg_constraint WHERE conname = 'fk_tenant_members_created_by'
    ) THEN
        ALTER TABLE tenant_members
            ADD CONSTRAINT fk_tenant_members_created_by FOREIGN KEY (created_by)
            REFERENCES users(user_id) ON DELETE SET NULL;
    END IF;

    IF NOT EXISTS (
        SELECT 1 FROM pg_constraint WHERE conname = 'fk_tenant_members_updated_by'
    ) THEN
        ALTER TABLE tenant_members
            ADD CONSTRAINT fk_tenant_members_updated_by FOREIGN KEY (updated_by)
            REFERENCES users(user_id) ON DELETE SET NULL;
    END IF;
END$$;

-- ADD INDEXES
CREATE INDEX IF NOT EXISTS idx_tenant_members_tenant_id ON tenant_members (tenant_id);
CREATE INDEX IF NOT EXISTS idx_tenant_members_user_id ON tenant_members (user_id);
CREATE INDEX IF NOT EXISTS idx_tenant_members_tenant_user_fk ON tenant_members (tenant_id, user_id);
CREATE UNIQUE INDEX IF NOT EXISTS uq_tenant_members_tenant_user ON tenant_members (tenant_id, user_id) WHERE deleted_at IS NULL;
-- A live tenant can have at most one owner. The service layer additionally
-- prevents removing/demoting that owner without an atomic ownership transfer.
CREATE UNIQUE INDEX IF NOT EXISTS uq_tenant_members_one_owner ON tenant_members (tenant_id) WHERE role = 'owner' AND deleted_at IS NULL;
CREATE INDEX IF NOT EXISTS idx_tenant_members_created_at ON tenant_members (created_at);

-- MTN-011: the root tenant's owner is set by setup and never changes, so its
-- live owner row cannot be demoted, re-pointed, soft-deleted or deleted (which
-- also refuses deleting that account, as the FK cascades here). With the
-- one-owner index this keeps the root from being re-owned below the API. The
-- Go guards (tenant.refuseSystemTenantChange) give the clean API errors.
CREATE OR REPLACE FUNCTION protect_system_tenant_owner() RETURNS TRIGGER AS $$
BEGIN
    IF OLD.role = 'owner' AND OLD.deleted_at IS NULL
       AND EXISTS (SELECT 1 FROM tenants WHERE tenant_id = OLD.tenant_id AND is_system)
       AND (TG_OP = 'DELETE'
            OR NEW.role <> OLD.role
            OR NEW.user_id <> OLD.user_id
            OR NEW.tenant_id <> OLD.tenant_id
            OR NEW.deleted_at IS NOT NULL) THEN
        RAISE EXCEPTION 'the system tenant''s owner cannot change';
    END IF;
    IF TG_OP = 'DELETE' THEN
        RETURN OLD;
    END IF;
    RETURN NEW;
END;
$$ LANGUAGE plpgsql;

DROP TRIGGER IF EXISTS trg_tenant_members_protect_system_owner ON tenant_members;
CREATE TRIGGER trg_tenant_members_protect_system_owner
    BEFORE UPDATE OR DELETE ON tenant_members
    FOR EACH ROW EXECUTE FUNCTION protect_system_tenant_owner();

-- DAT-015: every foreign key leads an index, so a parent delete's
-- CASCADE / SET NULL / RESTRICT check is an index lookup, not a scan.
CREATE INDEX IF NOT EXISTS idx_tenant_members_created_by_fk ON tenant_members (created_by) WHERE created_by IS NOT NULL;
CREATE INDEX IF NOT EXISTS idx_tenant_members_updated_by_fk ON tenant_members (updated_by) WHERE updated_by IS NOT NULL;
`
	return db.Exec(sql).Error
}
