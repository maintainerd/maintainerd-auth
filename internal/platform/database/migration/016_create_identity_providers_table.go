package migration

import (
	"gorm.io/gorm"
)

func CreateIdentityProviderTable(db *gorm.DB) error {
	sql := `
-- CREATE TABLE
CREATE TABLE IF NOT EXISTS identity_providers (
    identity_provider_id    BIGSERIAL PRIMARY KEY,
    identity_provider_uuid  UUID NOT NULL UNIQUE,
    tenant_id               BIGINT NOT NULL,
    name                    VARCHAR(100) NOT NULL,
    display_name            VARCHAR(255) NOT NULL,
    provider                VARCHAR(100) NOT NULL,
    provider_type           VARCHAR(100) NOT NULL,
    -- Globally unique when present; absent is NULL (nullempty serializer), never
    -- '', which would hold the single '' slot of the unique key (DAT-017).
    identifier              VARCHAR(512)
        CONSTRAINT chk_identity_providers_identifier_not_blank CHECK (identifier IS NULL OR btrim(identifier) <> ''),
    issuer                          VARCHAR(512),
    provider_client_id              VARCHAR(512),
    provider_client_secret_encrypted TEXT,
    allow_jit_provisioning          BOOLEAN NOT NULL DEFAULT FALSE,
    allow_registration              BOOLEAN NOT NULL DEFAULT TRUE,
    allow_token_federation          BOOLEAN NOT NULL DEFAULT FALSE,
    allow_token_exchange            BOOLEAN NOT NULL DEFAULT FALSE,
    -- DAT-016: always a JSON object; the service stores an omitted or null config as '{}'.
    config                  JSONB NOT NULL DEFAULT '{}'
        CONSTRAINT chk_identity_providers_config_object CHECK (jsonb_typeof(config) = 'object'),
    -- SAML signing certificate expiry (queryable without parsing config JSONB)
    certificate_expires_at  TIMESTAMPTZ,
    status                  VARCHAR(20) NOT NULL DEFAULT 'inactive',
    is_default              BOOLEAN NOT NULL DEFAULT FALSE,
    is_system               BOOLEAN NOT NULL DEFAULT FALSE,
    created_by              BIGINT,
    updated_by              BIGINT,
    created_at              TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at              TIMESTAMPTZ NOT NULL DEFAULT now(),
    deleted_at              TIMESTAMPTZ
);

-- ADD CONSTRAINTS (safe)
DO $$
BEGIN
    IF NOT EXISTS (
        SELECT 1 FROM pg_constraint WHERE conname = 'fk_identity_providers_tenant_id'
    ) THEN
        ALTER TABLE identity_providers
            ADD CONSTRAINT fk_identity_providers_tenant_id FOREIGN KEY (tenant_id)
            REFERENCES tenants(tenant_id) ON DELETE CASCADE;
    END IF;

    IF NOT EXISTS (
        SELECT 1 FROM pg_constraint WHERE conname = 'chk_identity_providers_provider_type'
    ) THEN
        ALTER TABLE identity_providers
            ADD CONSTRAINT chk_identity_providers_provider_type
            CHECK (provider_type IN ('system', 'social', 'enterprise', 'saml'));
    END IF;

    -- DAT-016: the provider vocabulary the IdP validator accepts (shared.IDPProvider*).
    IF NOT EXISTS (
        SELECT 1 FROM pg_constraint WHERE conname = 'chk_identity_providers_provider'
    ) THEN
        ALTER TABLE identity_providers
            ADD CONSTRAINT chk_identity_providers_provider
            CHECK (provider IN ('maintainerd', 'cognito', 'auth0', 'google', 'facebook', 'github', 'gitlab', 'microsoft', 'linkedin', 'twitter', 'saml'));
    END IF;

    IF NOT EXISTS (
        SELECT 1 FROM pg_constraint WHERE conname = 'chk_identity_providers_status'
    ) THEN
        ALTER TABLE identity_providers
            ADD CONSTRAINT chk_identity_providers_status
            CHECK (status IN ('active', 'inactive'));
    END IF;
END$$;

-- ADD INDEXES
CREATE UNIQUE INDEX IF NOT EXISTS uq_identity_providers_tenant_name ON identity_providers (tenant_id, name) WHERE deleted_at IS NULL;
CREATE INDEX IF NOT EXISTS idx_identity_providers_display_name ON identity_providers (display_name);
CREATE INDEX IF NOT EXISTS idx_identity_providers_provider ON identity_providers (provider);
CREATE INDEX IF NOT EXISTS idx_identity_providers_provider_type ON identity_providers (provider_type);
CREATE INDEX IF NOT EXISTS idx_identity_providers_identifier ON identity_providers (identifier);
CREATE UNIQUE INDEX IF NOT EXISTS uq_identity_providers_identifier ON identity_providers (identifier) WHERE deleted_at IS NULL;
CREATE INDEX IF NOT EXISTS idx_identity_providers_issuer ON identity_providers (issuer) WHERE issuer IS NOT NULL AND deleted_at IS NULL;
-- Issuer uniqueness is scoped per tenant so different tenants may federate to
-- the same remote issuer (e.g. two orgs pointing at the same external
-- Maintainerd instance). The built-in system provider has a NULL issuer and is
-- excluded by the partial predicate, so it is unaffected.
CREATE UNIQUE INDEX IF NOT EXISTS uq_identity_providers_issuer ON identity_providers (tenant_id, issuer) WHERE issuer IS NOT NULL AND deleted_at IS NULL;
CREATE INDEX IF NOT EXISTS idx_identity_providers_status ON identity_providers (status);
CREATE INDEX IF NOT EXISTS idx_identity_providers_created_at ON identity_providers (created_at);
CREATE INDEX IF NOT EXISTS idx_identity_providers_tenant_provider ON identity_providers (tenant_id, provider, provider_type) WHERE deleted_at IS NULL;
-- Exactly one built-in (system) provider per tenant: the seeded, undeletable
-- local identity store. Additional maintainerd providers are external (is_system
-- = false) and are unconstrained by this index.
CREATE UNIQUE INDEX IF NOT EXISTS uq_identity_providers_tenant_system ON identity_providers (tenant_id) WHERE is_system = true AND deleted_at IS NULL;
CREATE INDEX IF NOT EXISTS idx_identity_providers_cert_expires ON identity_providers (certificate_expires_at)
    WHERE certificate_expires_at IS NOT NULL AND deleted_at IS NULL;
-- DAT-001: target of the composite (tenant_id, identity_provider_id) foreign keys that keep
-- every row referencing this table inside the same tenant.
CREATE UNIQUE INDEX IF NOT EXISTS uq_identity_providers_tenant_pk ON identity_providers (tenant_id, identity_provider_id);
`
	return db.Exec(sql).Error
}
