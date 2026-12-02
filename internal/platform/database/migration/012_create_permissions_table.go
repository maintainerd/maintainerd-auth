package migration

import (
	"gorm.io/gorm"
)

func CreatePermissionTable(db *gorm.DB) error {
	sql := `
-- CREATE TABLE
CREATE TABLE IF NOT EXISTS permissions (
    permission_id       BIGSERIAL PRIMARY KEY,
    permission_uuid     UUID NOT NULL UNIQUE,
    tenant_id           BIGINT NOT NULL,
    api_id              BIGINT NOT NULL,
    name                VARCHAR(255) NOT NULL,
    -- NOT NULL DEFAULT '': see the note on apis.description.
    description         TEXT NOT NULL DEFAULT '',
    status              VARCHAR(20) NOT NULL DEFAULT 'active' CHECK (status IN ('active', 'inactive')),
    is_system           BOOLEAN NOT NULL DEFAULT FALSE,
    created_by          BIGINT,
    updated_by          BIGINT,
    created_at          TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at          TIMESTAMPTZ NOT NULL DEFAULT now(),
    deleted_at          TIMESTAMPTZ,

    -- A permission name IS the authorization token that policies and roles match on,
    -- so a blank one is never meaningful.
    CONSTRAINT chk_permissions_name CHECK (btrim(name) <> '')
);

-- ADD CONSTRAINTS
DO $$
BEGIN
    IF NOT EXISTS (
        SELECT 1 FROM pg_constraint WHERE conname = 'fk_permissions_tenant_id'
    ) THEN
        ALTER TABLE permissions
            ADD CONSTRAINT fk_permissions_tenant_id FOREIGN KEY (tenant_id)
            REFERENCES tenants(tenant_id) ON DELETE CASCADE;
    END IF;

    IF NOT EXISTS (
        SELECT 1 FROM pg_constraint WHERE conname = 'fk_permissions_api_id'
    ) THEN
        ALTER TABLE permissions
            ADD CONSTRAINT fk_permissions_api_id FOREIGN KEY (tenant_id, api_id)
            REFERENCES apis(tenant_id, api_id) ON DELETE CASCADE;
    END IF;
END$$;

-- ADD INDEXES
--
-- No index on permission_uuid (already UNIQUE), deleted_at (stores only NULLs), or
-- the low-cardinality status/is_system flags.

-- Permission names are unique inside a SERVICE boundary, not platform-wide and
-- not tenant-wide.
--
-- The ownership chain is service → api → permission. A bare permission name is
-- deliberately local to the resource API/service whose audience was verified.
-- That lets core and another product both define 'users:read:all' without one
-- grant bleeding into the other. Within one service, duplicate names are still
-- refused by permissionService.Create/Update via a join through apis.service_id,
-- because a token or policy bundle for that service would otherwise carry an
-- ambiguous name.
--
-- PostgreSQL cannot express that service-bound uniqueness directly from only
-- permissions.api_id without denormalising service_id onto this table, so the DB
-- keeps lookup indexes and the service layer owns the cross-table invariant.

-- Every listing is "tenant_id = ? ORDER BY created_at DESC".
CREATE INDEX IF NOT EXISTS idx_permissions_tenant_created_at ON permissions (tenant_id, created_at DESC) WHERE deleted_at IS NULL;

-- The API detail page lists an API's permissions, and the delete cascade updates by
-- api_id. Left non-partial so the cascade (which touches soft-deleted rows) is served.
CREATE INDEX IF NOT EXISTS idx_permissions_api_id ON permissions (api_id);

-- IAM-003: a name is unique inside its API (per-service uniqueness spans APIs and
-- is checked by the service layer; this is the race-free backstop).
CREATE UNIQUE INDEX IF NOT EXISTS uq_permissions_api_name ON permissions (api_id, name) WHERE deleted_at IS NULL;

-- Permission names are resolved by name during token issuance.
CREATE INDEX IF NOT EXISTS idx_permissions_tenant_name ON permissions (tenant_id, name) WHERE deleted_at IS NULL;

CREATE INDEX IF NOT EXISTS idx_permissions_tenant_id ON permissions (tenant_id);
-- DAT-001: target of the composite (tenant_id, permission_id) foreign keys that keep
-- every row referencing this table inside the same tenant.
CREATE UNIQUE INDEX IF NOT EXISTS uq_permissions_tenant_pk ON permissions (tenant_id, permission_id);
`
	return db.Exec(sql).Error
}
