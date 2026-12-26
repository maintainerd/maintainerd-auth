package migration

// CreateBrandingTable creates the branding table — per-tenant visual identity
// (logo + colors) consumed by both auth-console and auth-identity. A tenant has
// many branding rows: one immutable system record (is_system) and any number of
// custom ones, with exactly one active (is_active) that drives the global look.
// Theme tokens (primary/secondary colors, panel/sidebar/app backgrounds,
// fonts, …), the hosted-login layout, and logo label preferences all live in
// the `metadata` JSONB so the palette can grow without schema changes. Only
// stable, first-class fields get columns (logo, favicon, legal URLs). Custom
// CSS remains unsupported.
var CreateBrandingTable = Migration{`
-- CREATE TABLE
CREATE TABLE IF NOT EXISTS branding (
    branding_id          BIGSERIAL PRIMARY KEY,
    branding_uuid        UUID NOT NULL UNIQUE,
    tenant_id            BIGINT NOT NULL,
    -- DAT-017: optional text is NOT NULL DEFAULT '' (the Go models are non-pointer
    -- strings), so '' is the one spelling of "not set".
    name                 VARCHAR(100) NOT NULL DEFAULT '',
    company_name         VARCHAR(255) NOT NULL DEFAULT '',
    logo_url             VARCHAR(2048) NOT NULL DEFAULT '',
    logo_data            BYTEA,
    logo_content_type    VARCHAR(255) NOT NULL DEFAULT '',
    favicon_url          VARCHAR(2048) NOT NULL DEFAULT '',
    support_url          VARCHAR(2048) NOT NULL DEFAULT '',
    privacy_policy_url   VARCHAR(2048) NOT NULL DEFAULT '',
    terms_of_service_url VARCHAR(2048) NOT NULL DEFAULT '',
    -- DAT-016: always a JSON object (the handler merges preferences into one).
    metadata             JSONB NOT NULL DEFAULT '{}'
        CONSTRAINT chk_branding_metadata_object CHECK (jsonb_typeof(metadata) = 'object'),
    is_system            BOOLEAN NOT NULL DEFAULT false,
    is_active            BOOLEAN NOT NULL DEFAULT false,
    created_by           BIGINT,
    updated_by           BIGINT,
    created_at           TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at           TIMESTAMPTZ NOT NULL DEFAULT now(),
    deleted_at           TIMESTAMPTZ
);

-- ADD CONSTRAINTS
DO $$
BEGIN
    IF NOT EXISTS (
        SELECT 1 FROM pg_constraint WHERE conname = 'fk_branding_tenant_id'
    ) THEN
        ALTER TABLE branding
            ADD CONSTRAINT fk_branding_tenant_id FOREIGN KEY (tenant_id)
            REFERENCES tenants(tenant_id) ON DELETE CASCADE;
    END IF;
END$$;

-- NOTE: FK constraints for created_by/updated_by are added in 029_create_users_table.go
-- (users table) since this table is created before users.

-- CREATE INDEXES
CREATE INDEX IF NOT EXISTS idx_branding_created_at ON branding (created_at);

-- At most one active branding per tenant (ignoring soft-deleted rows).
CREATE UNIQUE INDEX IF NOT EXISTS uq_branding_active_per_tenant
    ON branding (tenant_id) WHERE is_active AND deleted_at IS NULL;
-- One theme per name, spelled in any case, as the service checks (PLT-060).
CREATE UNIQUE INDEX IF NOT EXISTS uq_branding_tenant_name
    ON branding (tenant_id, lower(btrim(name))) WHERE deleted_at IS NULL;
-- DAT-001: target of the composite (tenant_id, branding_id) foreign keys that keep
-- every row referencing this table inside the same tenant.
CREATE UNIQUE INDEX IF NOT EXISTS uq_branding_tenant_pk ON branding (tenant_id, branding_id);
`}
