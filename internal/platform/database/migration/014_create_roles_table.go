package migration

import (
	"gorm.io/gorm"
)

func CreateRoleTable(db *gorm.DB) error {
	sql := `
-- CREATE TABLE
CREATE TABLE IF NOT EXISTS roles (
    role_id     BIGSERIAL PRIMARY KEY,
    role_uuid   UUID UNIQUE NOT NULL,
    tenant_id   BIGINT NOT NULL,
    name        VARCHAR(255) NOT NULL,
    -- DAT-017: optional text is NOT NULL DEFAULT '' (the Go models are non-pointer
    -- strings), so '' is the one spelling of "not set".
    description TEXT NOT NULL DEFAULT '',
    status      VARCHAR(16) NOT NULL DEFAULT 'inactive',
    is_default  BOOLEAN NOT NULL DEFAULT FALSE,
    is_system   BOOLEAN NOT NULL DEFAULT FALSE,
    created_by  BIGINT,
    updated_by  BIGINT,
    created_at  TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at  TIMESTAMPTZ NOT NULL DEFAULT now(),
    deleted_at  TIMESTAMPTZ,
    -- DAT-016: an enum typo or a non-object config is rejected at write time,
    -- not silently decoded to defaults later.
    CONSTRAINT chk_roles_status CHECK (status IN ('active', 'inactive'))
);

-- ADD CONSTRAINTS (safe)
DO $$
BEGIN
    IF NOT EXISTS (
        SELECT 1 FROM pg_constraint WHERE conname = 'fk_roles_tenant_id'
    ) THEN
        ALTER TABLE roles
            ADD CONSTRAINT fk_roles_tenant_id FOREIGN KEY (tenant_id)
            REFERENCES tenants(tenant_id) ON DELETE CASCADE;
    END IF;
END$$;

-- ADD INDEXES
CREATE UNIQUE INDEX IF NOT EXISTS uq_roles_tenant_name ON roles (tenant_id, name) WHERE deleted_at IS NULL;
CREATE INDEX IF NOT EXISTS idx_roles_status ON roles (status);
CREATE INDEX IF NOT EXISTS idx_roles_created_at ON roles (created_at);
-- DAT-001: target of the composite (tenant_id, role_id) foreign keys that keep
-- every row referencing this table inside the same tenant.
CREATE UNIQUE INDEX IF NOT EXISTS uq_roles_tenant_pk ON roles (tenant_id, role_id);
`
	return db.Exec(sql).Error
}
