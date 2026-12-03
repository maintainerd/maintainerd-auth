package migration

import (
	"gorm.io/gorm"
)

// CreateSecuritySettingsAuditTable creates the security_settings_audit table
// for tracking changes to tenant-level security configuration.
// Append-only log — no soft delete, no updated_at.
func CreateSecuritySettingsAuditTable(db *gorm.DB) error {
	sql := `
-- CREATE TABLE
CREATE TABLE IF NOT EXISTS security_settings_audit (
    security_settings_audit_id   BIGSERIAL PRIMARY KEY,
    security_settings_audit_uuid UUID NOT NULL UNIQUE,
    tenant_id                    BIGINT NOT NULL,
    security_setting_id          BIGINT NOT NULL,
    change_type                  VARCHAR(50) NOT NULL,
    old_config                   JSONB,
    new_config                   JSONB,
    ip_address                   INET,
    user_agent                   TEXT,
    created_by                   BIGINT,
    created_at                   TIMESTAMPTZ NOT NULL DEFAULT now(),
    -- DAT-016: "update_<section>_config", one per security_settings section.
    CONSTRAINT chk_security_settings_audit_change_type CHECK (change_type IN (
        'update_mfa_config', 'update_password_config', 'update_session_config',
        'update_threat_config', 'update_lockout_config', 'update_registration_config',
        'update_token_config'
    ))
);

-- ADD CONSTRAINTS
DO $$
BEGIN
    IF NOT EXISTS (
        SELECT 1 FROM pg_constraint WHERE conname = 'fk_security_settings_audit_tenant_id'
    ) THEN
        ALTER TABLE security_settings_audit
            ADD CONSTRAINT fk_security_settings_audit_tenant_id FOREIGN KEY (tenant_id)
            REFERENCES tenants(tenant_id) ON DELETE CASCADE;
    END IF;

    IF NOT EXISTS (
        SELECT 1 FROM pg_constraint WHERE conname = 'fk_security_settings_audit_security_setting_id'
    ) THEN
        ALTER TABLE security_settings_audit
            ADD CONSTRAINT fk_security_settings_audit_security_setting_id FOREIGN KEY (tenant_id, security_setting_id)
            REFERENCES security_settings(tenant_id, security_setting_id) ON DELETE CASCADE;
    END IF;

    IF NOT EXISTS (
        SELECT 1 FROM pg_constraint WHERE conname = 'fk_security_settings_audit_created_by'
    ) THEN
        ALTER TABLE security_settings_audit
            ADD CONSTRAINT fk_security_settings_audit_created_by FOREIGN KEY (created_by)
            REFERENCES users(user_id) ON DELETE SET NULL;
    END IF;
END$$;

-- CREATE INDEXES
CREATE INDEX IF NOT EXISTS idx_security_settings_audit_tenant_id ON security_settings_audit (tenant_id);
CREATE INDEX IF NOT EXISTS idx_security_settings_audit_security_setting_id ON security_settings_audit (security_setting_id);
CREATE INDEX IF NOT EXISTS idx_security_settings_audit_change_type ON security_settings_audit (change_type);
CREATE INDEX IF NOT EXISTS idx_security_settings_audit_created_by ON security_settings_audit (created_by);
CREATE INDEX IF NOT EXISTS idx_security_settings_audit_created_at ON security_settings_audit (created_at);
`

	return db.Exec(sql).Error
}
