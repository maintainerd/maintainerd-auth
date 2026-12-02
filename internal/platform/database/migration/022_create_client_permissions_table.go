package migration

import (
	"gorm.io/gorm"
)

func CreateClientPermissionTable(db *gorm.DB) error {
	sql := `
-- CREATE TABLE
CREATE TABLE IF NOT EXISTS client_permissions (
    client_permission_id   BIGSERIAL PRIMARY KEY,
    client_permission_uuid UUID NOT NULL UNIQUE,
    tenant_id              BIGINT NOT NULL,
    client_api_id          BIGINT NOT NULL,
    permission_id          BIGINT NOT NULL,
    created_at             TIMESTAMPTZ NOT NULL DEFAULT now()
);

-- ADD CONSTRAINTS
DO $$
BEGIN
    IF NOT EXISTS (
        SELECT 1 FROM pg_constraint WHERE conname = 'fk_client_permissions_client_api_id'
    ) THEN
        ALTER TABLE client_permissions
            ADD CONSTRAINT fk_client_permissions_client_api_id FOREIGN KEY (tenant_id, client_api_id)
            REFERENCES client_apis(tenant_id, client_api_id) ON DELETE CASCADE;
    END IF;

    IF NOT EXISTS (
        SELECT 1 FROM pg_constraint WHERE conname = 'fk_client_permissions_permission_id'
    ) THEN
        ALTER TABLE client_permissions
            ADD CONSTRAINT fk_client_permissions_permission_id FOREIGN KEY (tenant_id, permission_id)
            REFERENCES permissions(tenant_id, permission_id) ON DELETE CASCADE;
    END IF;

    IF NOT EXISTS (
        SELECT 1 FROM pg_constraint WHERE conname = 'uq_client_permissions_api_permission'
    ) THEN
        ALTER TABLE client_permissions
            ADD CONSTRAINT uq_client_permissions_api_permission UNIQUE (client_api_id, permission_id);
    END IF;
END$$;

-- ADD INDEXES
CREATE INDEX IF NOT EXISTS idx_client_permissions_uuid ON client_permissions (client_permission_uuid);
CREATE INDEX IF NOT EXISTS idx_client_permissions_client_api_id ON client_permissions (client_api_id);
CREATE INDEX IF NOT EXISTS idx_client_permissions_permission_id ON client_permissions (permission_id);
-- DAT-001: a link row has no tenant of its own, so it takes its parent's on
-- insert and the composite foreign keys reject a link whose two sides live in
-- different tenants. Callers never set it.
DROP TRIGGER IF EXISTS trg_client_permissions_tenant_id ON client_permissions;
CREATE TRIGGER trg_client_permissions_tenant_id BEFORE INSERT ON client_permissions
    FOR EACH ROW EXECUTE FUNCTION fill_tenant_id_from_parent('client_apis', 'client_api_id');
`

	return db.Exec(sql).Error
}
