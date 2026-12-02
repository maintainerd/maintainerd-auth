package migration

import (
	"gorm.io/gorm"
)

// CreateSecuritySettingsTable creates the security_settings table scoped to a
// tenant. Each tenant gets exactly one row that holds JSONB configs for MFA,
// passwords, sessions, threat detection, lockout, registration, and tokens.
// 1:1 with tenant, cascade-deletes with parent — no soft delete needed.
func CreateSecuritySettingsTable(db *gorm.DB) error {
	sql := `
-- CREATE TABLE
CREATE TABLE IF NOT EXISTS security_settings (
    security_setting_id     BIGSERIAL PRIMARY KEY,
    security_setting_uuid   UUID NOT NULL UNIQUE,
    tenant_id               BIGINT NOT NULL,
    mfa_config              JSONB NOT NULL DEFAULT '{}'::jsonb,
    password_config         JSONB NOT NULL DEFAULT '{}'::jsonb,
    session_config          JSONB NOT NULL DEFAULT '{}'::jsonb,
    threat_config           JSONB NOT NULL DEFAULT '{}'::jsonb,
    lockout_config          JSONB NOT NULL DEFAULT '{}'::jsonb,
    registration_config     JSONB NOT NULL DEFAULT '{}'::jsonb,
    token_config            JSONB NOT NULL DEFAULT '{}'::jsonb,
    version                 INTEGER NOT NULL DEFAULT 1,
    created_by              BIGINT,
    updated_by              BIGINT,
    created_at              TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at              TIMESTAMPTZ NOT NULL DEFAULT now(),
    -- DAT-016: an enum typo or a non-object config is rejected at write time,
    -- not silently decoded to defaults later.
    CONSTRAINT chk_security_settings_mfa_config_object CHECK (jsonb_typeof(mfa_config) = 'object'),
    CONSTRAINT chk_security_settings_password_config_object CHECK (jsonb_typeof(password_config) = 'object'),
    CONSTRAINT chk_security_settings_session_config_object CHECK (jsonb_typeof(session_config) = 'object'),
    CONSTRAINT chk_security_settings_threat_config_object CHECK (jsonb_typeof(threat_config) = 'object'),
    CONSTRAINT chk_security_settings_lockout_config_object CHECK (jsonb_typeof(lockout_config) = 'object'),
    CONSTRAINT chk_security_settings_registration_config_object CHECK (jsonb_typeof(registration_config) = 'object'),
    CONSTRAINT chk_security_settings_token_config_object CHECK (jsonb_typeof(token_config) = 'object')
);

-- ADD CONSTRAINTS
DO $$
BEGIN
    IF NOT EXISTS (
        SELECT 1 FROM pg_constraint WHERE conname = 'fk_security_settings_tenant_id'
    ) THEN
        ALTER TABLE security_settings
            ADD CONSTRAINT fk_security_settings_tenant_id FOREIGN KEY (tenant_id)
            REFERENCES tenants(tenant_id) ON DELETE CASCADE;
    END IF;

    IF NOT EXISTS (
        SELECT 1 FROM pg_constraint WHERE conname = 'fk_security_settings_created_by'
    ) THEN
        ALTER TABLE security_settings
            ADD CONSTRAINT fk_security_settings_created_by FOREIGN KEY (created_by)
            REFERENCES users(user_id) ON DELETE SET NULL;
    END IF;

    IF NOT EXISTS (
        SELECT 1 FROM pg_constraint WHERE conname = 'fk_security_settings_updated_by'
    ) THEN
        ALTER TABLE security_settings
            ADD CONSTRAINT fk_security_settings_updated_by FOREIGN KEY (updated_by)
            REFERENCES users(user_id) ON DELETE SET NULL;
    END IF;
END$$;

-- CREATE INDEXES
CREATE UNIQUE INDEX IF NOT EXISTS uq_security_settings_tenant_id ON security_settings (tenant_id);
CREATE INDEX IF NOT EXISTS idx_security_settings_version ON security_settings (version);
CREATE INDEX IF NOT EXISTS idx_security_settings_created_at ON security_settings (created_at);
-- DAT-001: target of the composite (tenant_id, security_setting_id) foreign keys that keep
-- every row referencing this table inside the same tenant.
CREATE UNIQUE INDEX IF NOT EXISTS uq_security_settings_tenant_pk ON security_settings (tenant_id, security_setting_id);

-- DAT-015: every foreign key leads an index, so a parent delete's
-- CASCADE / SET NULL / RESTRICT check is an index lookup, not a scan.
CREATE INDEX IF NOT EXISTS idx_security_settings_created_by_fk ON security_settings (created_by) WHERE created_by IS NOT NULL;
CREATE INDEX IF NOT EXISTS idx_security_settings_updated_by_fk ON security_settings (updated_by) WHERE updated_by IS NOT NULL;
`

	return db.Exec(sql).Error
}
