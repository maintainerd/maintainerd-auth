package migration

import (
	"gorm.io/gorm"
)

// CreateRolePoliciesTable creates role_policies, the attachment that makes a
// role (and every user holding it) a PDP principal (IAM-008). It mirrors
// service_policies: tenant-consistent composite foreign keys, tenant_id filled
// from the role.
func CreateRolePoliciesTable(db *gorm.DB) error {
	sql := `
-- CREATE TABLE
CREATE TABLE IF NOT EXISTS role_policies (
    role_policy_id   BIGSERIAL PRIMARY KEY,
    role_policy_uuid UUID NOT NULL UNIQUE,
    tenant_id        BIGINT NOT NULL,
    role_id          BIGINT NOT NULL,
    policy_id        BIGINT NOT NULL,
    created_at       TIMESTAMPTZ NOT NULL DEFAULT now(),

    CONSTRAINT uq_role_policies_role_policy UNIQUE (role_id, policy_id)
);

-- ADD CONSTRAINTS
DO $$
BEGIN
    IF NOT EXISTS (
        SELECT 1 FROM pg_constraint WHERE conname = 'fk_role_policies_role_id'
    ) THEN
        ALTER TABLE role_policies
            ADD CONSTRAINT fk_role_policies_role_id FOREIGN KEY (tenant_id, role_id)
            REFERENCES roles(tenant_id, role_id) ON DELETE CASCADE;
    END IF;

    IF NOT EXISTS (
        SELECT 1 FROM pg_constraint WHERE conname = 'fk_role_policies_policy_id'
    ) THEN
        ALTER TABLE role_policies
            ADD CONSTRAINT fk_role_policies_policy_id FOREIGN KEY (tenant_id, policy_id)
            REFERENCES policies(tenant_id, policy_id) ON DELETE CASCADE;
    END IF;
END$$;

-- ADD INDEXES
CREATE INDEX IF NOT EXISTS idx_role_policies_policy_id ON role_policies (policy_id);

-- DAT-001: a link row takes its tenant from its role (function created in 009).
DROP TRIGGER IF EXISTS trg_role_policies_tenant_id ON role_policies;
CREATE TRIGGER trg_role_policies_tenant_id BEFORE INSERT ON role_policies
    FOR EACH ROW EXECUTE FUNCTION fill_tenant_id_from_parent('roles', 'role_id');
`

	return db.Exec(sql).Error
}
