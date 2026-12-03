package migration

import (
	"gorm.io/gorm"
)

// CreateEventTypesTable creates the event_types canonical catalog table.
func CreateEventTypesTable(db *gorm.DB) error {
	sql := `
-- CREATE TABLE
CREATE TABLE IF NOT EXISTS event_types (
    event_type_id           BIGSERIAL PRIMARY KEY,
    event_type_uuid         UUID NOT NULL UNIQUE,
    tenant_id               BIGINT NOT NULL REFERENCES tenants(tenant_id) ON DELETE CASCADE,
    key                     VARCHAR(100) NOT NULL,
    category                VARCHAR(50) NOT NULL,
    -- DAT-017: optional text is NOT NULL DEFAULT '' (the Go models are non-pointer
    -- strings), so '' is the one spelling of "not set".
    description             TEXT NOT NULL DEFAULT '',
    version                 INTEGER NOT NULL DEFAULT 1,
    is_active               BOOLEAN NOT NULL DEFAULT true,
    created_at              TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at              TIMESTAMPTZ NOT NULL DEFAULT now(),
    -- DAT-016: event.Category* constants.
    CONSTRAINT chk_event_types_category CHECK (category IN (
        'USER', 'TENANT', 'IAM', 'CLIENT', 'SESSION', 'SERVICE', 'API'
    ))
);

-- CREATE INDEXES
-- Event types are tenant-scoped: key is unique per tenant, not globally.
CREATE UNIQUE INDEX IF NOT EXISTS uq_event_types_tenant_key ON event_types (tenant_id, key);
CREATE INDEX IF NOT EXISTS idx_event_types_category ON event_types (category);
CREATE INDEX IF NOT EXISTS idx_event_types_is_active ON event_types (is_active);
-- DAT-001: target of the composite (tenant_id, event_type_id) foreign keys that keep
-- every row referencing this table inside the same tenant.
CREATE UNIQUE INDEX IF NOT EXISTS uq_event_types_tenant_pk ON event_types (tenant_id, event_type_id);
`

	return db.Exec(sql).Error
}
