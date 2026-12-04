package migration

import (
	"gorm.io/gorm"
)

func CreateTenantTable(db *gorm.DB) error {
	sql := `
-- CREATE TABLE
CREATE TABLE IF NOT EXISTS tenants (
    tenant_id      BIGSERIAL PRIMARY KEY,
    tenant_uuid    UUID NOT NULL UNIQUE,
    name           VARCHAR(63) NOT NULL,
    -- DAT-017: optional text is NOT NULL DEFAULT '' (the Go models are non-pointer
    -- strings), so '' is the one spelling of "not set".
    display_name   VARCHAR(255) NOT NULL DEFAULT '',
    description    TEXT NOT NULL DEFAULT '',
    status         VARCHAR(20) NOT NULL DEFAULT 'active',
    is_system      BOOLEAN NOT NULL DEFAULT FALSE,
    metadata       JSONB NOT NULL DEFAULT '{}',
    created_by     BIGINT,
    updated_by     BIGINT,
    created_at     TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at     TIMESTAMPTZ NOT NULL DEFAULT now(),
    deleted_at     TIMESTAMPTZ,
    -- DAT-016: an enum typo or a non-object config is rejected at write time,
    -- not silently decoded to defaults later.
    CONSTRAINT chk_tenants_status CHECK (status IN ('active', 'inactive', 'pending', 'suspended')),
    CONSTRAINT chk_tenants_metadata_object CHECK (jsonb_typeof(metadata) = 'object')
);

-- ADD INDEXES
-- name is the unique, DNS-safe subdomain slug ({tenant}.auth.maintainerd.local).
CREATE UNIQUE INDEX IF NOT EXISTS uq_tenants_name ON tenants (name) WHERE deleted_at IS NULL;
CREATE INDEX IF NOT EXISTS idx_tenants_status ON tenants (status);
CREATE INDEX IF NOT EXISTS idx_tenants_is_system ON tenants (is_system);
-- Singleton guarantee: exactly one system tenant (the root) can ever exist.
-- Soft-deleted rows count too (MTN-011), or a soft-deleted root would admit a
-- second one; the trigger below refuses that soft-delete anyway.
CREATE UNIQUE INDEX IF NOT EXISTS uq_tenants_single_system ON tenants (is_system) WHERE is_system;
CREATE INDEX IF NOT EXISTS idx_tenants_created_at ON tenants (created_at);

-- MTN-011: the root tenant owns this install. Its identity (tenant_id,
-- tenant_uuid, name, is_system) and status never change and it is never
-- deleted or soft-deleted, whatever SQL path tries. The one allowed change is
-- setup's activation, pending -> active (setup CreateAdmin / CompleteSetup);
-- since nothing can move it back to pending, that happens once. Display name,
-- description and metadata stay editable. The Go guards
-- (tenant.refuseSystemTenantChange) give the clean API errors; this is the floor.
CREATE OR REPLACE FUNCTION protect_system_tenant() RETURNS TRIGGER AS $$
BEGIN
    IF TG_OP = 'DELETE' THEN
        IF OLD.is_system THEN
            RAISE EXCEPTION 'the system tenant cannot be deleted';
        END IF;
        RETURN OLD;
    END IF;
    IF NEW.is_system AND NOT OLD.is_system THEN
        RAISE EXCEPTION 'a tenant cannot become the system tenant';
    END IF;
    IF OLD.is_system AND (
           NOT NEW.is_system
        OR NEW.tenant_id <> OLD.tenant_id
        OR NEW.tenant_uuid <> OLD.tenant_uuid
        OR NEW.name <> OLD.name
        OR NEW.deleted_at IS NOT NULL
        OR (NEW.status <> OLD.status AND NOT (OLD.status = 'pending' AND NEW.status = 'active'))
    ) THEN
        RAISE EXCEPTION 'the system tenant''s identity and status cannot change';
    END IF;
    RETURN NEW;
END;
$$ LANGUAGE plpgsql;

DROP TRIGGER IF EXISTS trg_tenants_protect_system ON tenants;
CREATE TRIGGER trg_tenants_protect_system
    BEFORE UPDATE OR DELETE ON tenants
    FOR EACH ROW EXECUTE FUNCTION protect_system_tenant();
`
	return db.Exec(sql).Error
}
