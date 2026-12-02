package migration

import (
	"gorm.io/gorm"
)

func CreateUserRoleTable(db *gorm.DB) error {
	sql := `
-- CREATE TABLE
CREATE TABLE IF NOT EXISTS user_roles (
    user_role_id      BIGSERIAL PRIMARY KEY,
    user_role_uuid    UUID NOT NULL UNIQUE,
    tenant_id         BIGINT NOT NULL,
    user_id           BIGINT NOT NULL,
    role_id           BIGINT NOT NULL,
    created_at        TIMESTAMPTZ NOT NULL DEFAULT now()
);

-- ADD CONSTRAINTS (safe)
DO $$
BEGIN
    IF NOT EXISTS (
        SELECT 1 FROM pg_constraint WHERE conname = 'fk_user_roles_user_id'
    ) THEN
        ALTER TABLE user_roles
            ADD CONSTRAINT fk_user_roles_user_id FOREIGN KEY (tenant_id, user_id)
            REFERENCES users(tenant_id, user_id) ON DELETE CASCADE;
    END IF;

    IF NOT EXISTS (
        SELECT 1 FROM pg_constraint WHERE conname = 'fk_user_roles_role_id'
    ) THEN
        ALTER TABLE user_roles
            ADD CONSTRAINT fk_user_roles_role_id FOREIGN KEY (tenant_id, role_id)
            REFERENCES roles(tenant_id, role_id) ON DELETE CASCADE;
    END IF;

    IF NOT EXISTS (
        SELECT 1 FROM pg_constraint WHERE conname = 'uq_user_roles_user_role'
    ) THEN
        ALTER TABLE user_roles
            ADD CONSTRAINT uq_user_roles_user_role UNIQUE (user_id, role_id);
    END IF;
END$$;

-- ADD INDEXES
CREATE INDEX IF NOT EXISTS idx_user_roles_uuid ON user_roles (user_role_uuid);
CREATE INDEX IF NOT EXISTS idx_user_roles_user_id ON user_roles (user_id);
CREATE INDEX IF NOT EXISTS idx_user_roles_role_id ON user_roles (role_id);
-- DAT-001: a link row has no tenant of its own, so it takes its parent's on
-- insert and the composite foreign keys reject a link whose two sides live in
-- different tenants. Callers never set it.
DROP TRIGGER IF EXISTS trg_user_roles_tenant_id ON user_roles;
CREATE TRIGGER trg_user_roles_tenant_id BEFORE INSERT ON user_roles
    FOR EACH ROW EXECUTE FUNCTION fill_tenant_id_from_parent('users', 'user_id');
`
	return db.Exec(sql).Error
}
