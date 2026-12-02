package migration

import "gorm.io/gorm"

func CreateClientRolesTable(db *gorm.DB) error {
	return db.Exec(`
CREATE TABLE IF NOT EXISTS client_roles (
    client_role_id   BIGSERIAL   PRIMARY KEY,
    client_role_uuid UUID        NOT NULL UNIQUE DEFAULT gen_random_uuid(),
    tenant_id        BIGINT NOT NULL,
    client_id        BIGINT      NOT NULL,
    role_id          BIGINT      NOT NULL,
    created_by       BIGINT,
    created_at       TIMESTAMPTZ NOT NULL DEFAULT now(),
    CONSTRAINT fk_client_roles_client FOREIGN KEY (tenant_id, client_id)
        REFERENCES clients(tenant_id, client_id) ON DELETE CASCADE,
    CONSTRAINT fk_client_roles_role FOREIGN KEY (tenant_id, role_id)
        REFERENCES roles(tenant_id, role_id) ON DELETE CASCADE
);
CREATE UNIQUE INDEX IF NOT EXISTS uq_client_roles_client_role
    ON client_roles (client_id, role_id);
CREATE INDEX IF NOT EXISTS idx_client_roles_client_id
    ON client_roles (client_id);
CREATE INDEX IF NOT EXISTS idx_client_roles_role_id
    ON client_roles (role_id);
-- DAT-001: a link row has no tenant of its own, so it takes its parent's on
-- insert and the composite foreign keys reject a link whose two sides live in
-- different tenants. Callers never set it.
DROP TRIGGER IF EXISTS trg_client_roles_tenant_id ON client_roles;
CREATE TRIGGER trg_client_roles_tenant_id BEFORE INSERT ON client_roles
    FOR EACH ROW EXECUTE FUNCTION fill_tenant_id_from_parent('clients', 'client_id');
`).Error
}
