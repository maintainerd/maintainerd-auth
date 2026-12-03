package migration

import (
	"gorm.io/gorm"
)

// CreateSMSConfigTable creates the sms_config table for tenant-level
// SMS delivery configuration (Twilio, SNS, Vonage, etc.).
func CreateSMSConfigTable(db *gorm.DB) error {
	sql := `
-- CREATE TABLE
CREATE TABLE IF NOT EXISTS sms_config (
    sms_config_id           BIGSERIAL PRIMARY KEY,
    sms_config_uuid         UUID NOT NULL UNIQUE,
    tenant_id               BIGINT NOT NULL,
    provider                VARCHAR(50) NOT NULL,
    -- DAT-017: optional text is NOT NULL DEFAULT '' (the Go models are non-pointer
    -- strings), so '' is the one spelling of "not set".
    account_sid             VARCHAR(255) NOT NULL DEFAULT '',
    auth_token_encrypted    TEXT NOT NULL DEFAULT '',
    from_number             VARCHAR(50) NOT NULL DEFAULT '',
    sender_id               VARCHAR(50) NOT NULL DEFAULT '',
    test_mode               BOOLEAN NOT NULL DEFAULT false,
    daily_send_limit        INTEGER NOT NULL DEFAULT 1000,
    status                  VARCHAR(20) NOT NULL DEFAULT 'active',
    metadata                JSONB NOT NULL DEFAULT '{}',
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
        SELECT 1 FROM pg_constraint WHERE conname = 'fk_sms_config_tenant_id'
    ) THEN
        ALTER TABLE sms_config
            ADD CONSTRAINT fk_sms_config_tenant_id FOREIGN KEY (tenant_id)
            REFERENCES tenants(tenant_id) ON DELETE CASCADE;
    END IF;

    IF NOT EXISTS (
        SELECT 1 FROM pg_constraint WHERE conname = 'chk_sms_config_status'
    ) THEN
        ALTER TABLE sms_config
            ADD CONSTRAINT chk_sms_config_status CHECK (status IN ('active', 'inactive'));
    END IF;

    IF NOT EXISTS (
        SELECT 1 FROM pg_constraint WHERE conname = 'chk_sms_config_provider'
    ) THEN
        ALTER TABLE sms_config
            ADD CONSTRAINT chk_sms_config_provider CHECK (provider IN ('twilio', 'sns', 'vonage', 'log'));
    END IF;
END$$;

-- CREATE INDEXES
CREATE INDEX IF NOT EXISTS idx_sms_config_tenant_id ON sms_config (tenant_id);
CREATE INDEX IF NOT EXISTS idx_sms_config_status ON sms_config (status);
CREATE INDEX IF NOT EXISTS idx_sms_config_created_at ON sms_config (created_at);
`

	return db.Exec(sql).Error
}
