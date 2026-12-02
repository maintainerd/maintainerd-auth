package migration

import (
	"gorm.io/gorm"
)

func CreateRolePermissionTable(db *gorm.DB) error {
	sql := `
-- CREATE TABLE
CREATE TABLE IF NOT EXISTS role_permissions (
    role_permission_id      BIGSERIAL PRIMARY KEY,
    role_permission_uuid    UUID NOT NULL UNIQUE,
    tenant_id               BIGINT NOT NULL,
    role_id                 BIGINT NOT NULL,
    permission_id           BIGINT NOT NULL,
    created_at              TIMESTAMPTZ NOT NULL DEFAULT now()
);

-- ADD CONSTRAINTS
DO $$
BEGIN
    IF NOT EXISTS (
        SELECT 1 FROM pg_constraint WHERE conname = 'fk_role_permissions_role_id'
    ) THEN
        ALTER TABLE role_permissions
            ADD CONSTRAINT fk_role_permissions_role_id FOREIGN KEY (tenant_id, role_id)
            REFERENCES roles(tenant_id, role_id) ON DELETE CASCADE;
    END IF;

    IF NOT EXISTS (
        SELECT 1 FROM pg_constraint WHERE conname = 'fk_role_permissions_permission_id'
    ) THEN
        ALTER TABLE role_permissions
            ADD CONSTRAINT fk_role_permissions_permission_id FOREIGN KEY (tenant_id, permission_id)
            REFERENCES permissions(tenant_id, permission_id) ON DELETE CASCADE;
    END IF;

    IF NOT EXISTS (
        SELECT 1 FROM pg_constraint WHERE conname = 'uq_role_permissions_role_permission'
    ) THEN
        ALTER TABLE role_permissions
            ADD CONSTRAINT uq_role_permissions_role_permission UNIQUE (role_id, permission_id);
    END IF;
END$$;

-- ADD INDEXES
CREATE INDEX IF NOT EXISTS idx_role_permissions_uuid ON role_permissions (role_permission_uuid);
CREATE INDEX IF NOT EXISTS idx_role_permissions_role_id ON role_permissions (role_id);
CREATE INDEX IF NOT EXISTS idx_role_permissions_permission_id ON role_permissions (permission_id);
-- DAT-001: a link row has no tenant of its own, so it takes its parent's on
-- insert and the composite foreign keys reject a link whose two sides live in
-- different tenants. Callers never set it.
DROP TRIGGER IF EXISTS trg_role_permissions_tenant_id ON role_permissions;
CREATE TRIGGER trg_role_permissions_tenant_id BEFORE INSERT ON role_permissions
    FOR EACH ROW EXECUTE FUNCTION fill_tenant_id_from_parent('roles', 'role_id');
`
	return db.Exec(sql).Error
}
