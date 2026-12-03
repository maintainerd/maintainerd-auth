package migration

import (
	"gorm.io/gorm"
)

// CreateWebhookEndpointsTable creates the webhook_endpoints table for
// tenant-level outbound event notification subscriptions.
func CreateWebhookEndpointsTable(db *gorm.DB) error {
	sql := `
-- CREATE TABLE
CREATE TABLE IF NOT EXISTS webhook_endpoints (
    webhook_endpoint_id     BIGSERIAL PRIMARY KEY,
    webhook_endpoint_uuid   UUID NOT NULL UNIQUE,
    tenant_id               BIGINT NOT NULL,
    url                     VARCHAR(2048) NOT NULL,
    -- DAT-017: optional text is NOT NULL DEFAULT '' (the Go models are non-pointer
    -- strings), so '' is the one spelling of "not set".
    secret_encrypted        TEXT NOT NULL DEFAULT '',
    subscribe_all           BOOLEAN NOT NULL DEFAULT false,
    max_retries             INTEGER NOT NULL DEFAULT 3,
    timeout_seconds         INTEGER NOT NULL DEFAULT 30,
    description             TEXT NOT NULL DEFAULT '',
    metadata                JSONB NOT NULL DEFAULT '{}',
    status                  VARCHAR(20) NOT NULL DEFAULT 'active',
    consecutive_failures    INTEGER NOT NULL DEFAULT 0,
    last_triggered_at       TIMESTAMPTZ,
    created_by              BIGINT,
    updated_by              BIGINT,
    created_at              TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at              TIMESTAMPTZ NOT NULL DEFAULT now(),
    deleted_at              TIMESTAMPTZ
);

-- ADD CONSTRAINTS
DO $$
BEGIN
    IF NOT EXISTS (
        SELECT 1 FROM pg_constraint WHERE conname = 'fk_webhook_endpoints_tenant_id'
    ) THEN
        ALTER TABLE webhook_endpoints
            ADD CONSTRAINT fk_webhook_endpoints_tenant_id FOREIGN KEY (tenant_id)
            REFERENCES tenants(tenant_id) ON DELETE CASCADE;
    END IF;

    IF NOT EXISTS (
        SELECT 1 FROM pg_constraint WHERE conname = 'chk_webhook_endpoints_status'
    ) THEN
        ALTER TABLE webhook_endpoints
            ADD CONSTRAINT chk_webhook_endpoints_status CHECK (status IN ('active', 'inactive', 'quarantined'));
    END IF;

    -- Audit FKs to users. webhook_endpoints is created after the users table
    -- (029_create_users_table.go), so unlike the pre-users tables it attaches these itself.
    IF NOT EXISTS (
        SELECT 1 FROM pg_constraint WHERE conname = 'fk_webhook_endpoints_created_by'
    ) THEN
        ALTER TABLE webhook_endpoints
            ADD CONSTRAINT fk_webhook_endpoints_created_by FOREIGN KEY (created_by)
            REFERENCES users(user_id) ON DELETE SET NULL;
    END IF;

    IF NOT EXISTS (
        SELECT 1 FROM pg_constraint WHERE conname = 'fk_webhook_endpoints_updated_by'
    ) THEN
        ALTER TABLE webhook_endpoints
            ADD CONSTRAINT fk_webhook_endpoints_updated_by FOREIGN KEY (updated_by)
            REFERENCES users(user_id) ON DELETE SET NULL;
    END IF;
END$$;

-- CREATE INDEXES
CREATE INDEX IF NOT EXISTS idx_webhook_endpoints_tenant_status ON webhook_endpoints (tenant_id, status) WHERE deleted_at IS NULL;
CREATE INDEX IF NOT EXISTS idx_webhook_endpoints_created_at ON webhook_endpoints (created_at);
-- DAT-001: target of the composite (tenant_id, webhook_endpoint_id) foreign keys that keep
-- every row referencing this table inside the same tenant.
CREATE UNIQUE INDEX IF NOT EXISTS uq_webhook_endpoints_tenant_pk ON webhook_endpoints (tenant_id, webhook_endpoint_id);

-- DAT-015: every foreign key leads an index, so a parent delete's
-- CASCADE / SET NULL / RESTRICT check is an index lookup, not a scan.
CREATE INDEX IF NOT EXISTS idx_webhook_endpoints_created_by_fk ON webhook_endpoints (created_by) WHERE created_by IS NOT NULL;
CREATE INDEX IF NOT EXISTS idx_webhook_endpoints_updated_by_fk ON webhook_endpoints (updated_by) WHERE updated_by IS NOT NULL;
`

	return db.Exec(sql).Error
}
