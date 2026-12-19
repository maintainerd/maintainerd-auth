package migration

// CreateUserTable is the SQL of migration 029.
var CreateUserTable = Migration{`
-- CREATE TABLE
-- Note: ` + "`fullname`" + ` was removed. Use Profile.first_name/last_name/display_name instead.
CREATE TABLE IF NOT EXISTS users (
    user_id                     BIGSERIAL PRIMARY KEY,
    user_uuid                   UUID NOT NULL UNIQUE,
    tenant_id                   BIGINT NOT NULL REFERENCES tenants(tenant_id) ON DELETE CASCADE,
    -- No '@': password login resolves the username column before email, so an
    -- email-shaped username would capture that address's login (IDP-013).
    username                    VARCHAR(255) NOT NULL
        CONSTRAINT chk_users_username_no_at CHECK (position('@' in username) = 0),
    -- NULL is the only spelling of "no email/phone": every users model maps
    -- these with the nullempty serializer, which writes '' as NULL (DAT-007).
    email                       VARCHAR(255)
        CONSTRAINT chk_users_email_not_blank CHECK (email IS NULL OR btrim(email) <> ''),
    phone                       VARCHAR(20)
        CONSTRAINT chk_users_phone_not_blank CHECK (phone IS NULL OR btrim(phone) <> ''),
    password                    TEXT,
    is_email_verified           BOOLEAN NOT NULL DEFAULT FALSE,
    is_phone_verified           BOOLEAN NOT NULL DEFAULT FALSE,
    status                      VARCHAR(20) NOT NULL DEFAULT 'active'
        CONSTRAINT chk_users_status CHECK (status IN (
            'active', 'inactive', 'pending', 'suspended'
        )),
    last_login_at               TIMESTAMPTZ,
    login_count                 INTEGER NOT NULL DEFAULT 0,
    email_verified_at           TIMESTAMPTZ,
    phone_verified_at           TIMESTAMPTZ,
    external_id                 VARCHAR(255),
    -- DAT-016: always a JSON object; the request DTOs reject null, arrays and scalars.
    metadata                    JSONB NOT NULL DEFAULT '{}'::jsonb
        CONSTRAINT chk_users_metadata_object CHECK (jsonb_typeof(metadata) = 'object'),
    force_password_change       BOOLEAN NOT NULL DEFAULT FALSE,
    password_changed_at         TIMESTAMPTZ,
    temporary_password_expires_at TIMESTAMPTZ,
    -- Self-service account deletion (D1): set when the user asks for deletion
    -- and the account is disabled; the erasure worker runs at
    -- deletion_scheduled_for unless the user or an admin cancels first.
    deletion_requested_at       TIMESTAMPTZ,
    deletion_scheduled_for      TIMESTAMPTZ,
    -- Email-change OTPs are routed through user_otps (channel='email_change',
    -- metadata->>'pending_email'); they are intentionally NOT stored on users.

    -- MFA status flags. is_totp_enabled / is_webauthn_enabled are denormalized
    -- caches (read on every login) kept in sync by the sync_totp_flag /
    -- sync_webauthn_flag triggers defined below. first_mfa_enrolled_at records
    -- the first-ever MFA enrollment: set once, never cleared.
    is_totp_enabled             BOOLEAN NOT NULL DEFAULT FALSE,
    is_webauthn_enabled         BOOLEAN NOT NULL DEFAULT FALSE,
    first_mfa_enrolled_at       TIMESTAMPTZ,

    created_by                  BIGINT,
    updated_by                  BIGINT,
    created_at                  TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at                  TIMESTAMPTZ NOT NULL DEFAULT now(),
    deleted_at                  TIMESTAMPTZ
-- DAT-023: every login updates last_login_at/login_count. Neither is indexed, so the
-- update is HOT (no index write) when the page has room; 10% free space gives it room.
) WITH (fillfactor = 90);

-- ADD INDEXES
-- Tenant-scoped uniqueness: users are isolated per tenant, so the same email
-- or username may exist independently in different tenants ("separate worlds").
-- Email and username are unique and matched case-insensitively (PLT-016):
-- Alice@x.io and alice@x.io are one account. Lookups use lower(...) to hit these.
CREATE UNIQUE INDEX IF NOT EXISTS uq_users_tenant_username ON users (tenant_id, lower(username)) WHERE deleted_at IS NULL;
-- A missing email is NULL (chk_users_email_not_blank), so any number of
-- email-less users can live in one tenant (DAT-007).
-- lower(): mailbox addresses are matched case-insensitively (AUN-005); the
-- FindByEmailAndTenantID lookups use the same expression, so they hit this index.
CREATE UNIQUE INDEX IF NOT EXISTS uq_users_tenant_email ON users (tenant_id, lower(email)) WHERE deleted_at IS NULL AND email IS NOT NULL;
CREATE INDEX IF NOT EXISTS idx_users_tenant_phone ON users (tenant_id, phone) WHERE deleted_at IS NULL AND phone IS NOT NULL;
-- SMS sign-in resolves the account by phone, so a VERIFIED phone belongs to one
-- account per tenant (IDP-022). Unverified numbers may repeat.
CREATE UNIQUE INDEX IF NOT EXISTS uq_users_tenant_verified_phone ON users (tenant_id, phone) WHERE deleted_at IS NULL AND phone IS NOT NULL AND is_phone_verified;
-- Substring search (ApplyILike: LOWER(col) LIKE '%x%') cannot use a btree.
-- pg_trgm is a trusted extension on Postgres 13+, so the database owner can
-- create it without superuser (DAT-011).
CREATE EXTENSION IF NOT EXISTS pg_trgm;
CREATE INDEX IF NOT EXISTS idx_users_username_trgm ON users USING gin (lower(username) gin_trgm_ops) WHERE deleted_at IS NULL;
CREATE INDEX IF NOT EXISTS idx_users_email_trgm ON users USING gin (lower(email) gin_trgm_ops) WHERE deleted_at IS NULL;
CREATE INDEX IF NOT EXISTS idx_users_phone_trgm ON users USING gin (lower(phone) gin_trgm_ops) WHERE deleted_at IS NULL;
-- (tenant_id, created_at, user_id) serves a tenant's default list order and its
-- keyset cursor (DAT-024). tenant_id leads so a tenant's first page reads its own
-- newest users, not every tenant's (DAT-026).
CREATE INDEX IF NOT EXISTS idx_users_created_at ON users (tenant_id, created_at, user_id);
-- With idx_user_identities_tenant_user, a tenant's capped user count merges over
-- its own live users index-only (DAT-011, tests/load). tenant_id leads so the
-- merge does not walk the other tenants' users below this tenant's ids (DAT-026).
CREATE INDEX IF NOT EXISTS idx_users_live_id ON users (tenant_id, user_id) WHERE deleted_at IS NULL;
CREATE INDEX IF NOT EXISTS idx_users_password_changed_at ON users(password_changed_at)
    WHERE password_changed_at IS NOT NULL;
CREATE INDEX IF NOT EXISTS idx_users_temporary_password_expires_at ON users(temporary_password_expires_at)
    WHERE temporary_password_expires_at IS NOT NULL;
-- DAT-023: no index on last_login_at. No query filters or sorts by it, and an indexed
-- column made every login a non-HOT update that wrote all of the indexes on users.
CREATE INDEX IF NOT EXISTS idx_users_external_id ON users (tenant_id, external_id)
    WHERE external_id IS NOT NULL;
CREATE INDEX IF NOT EXISTS idx_users_tenant_status ON users (tenant_id, status) WHERE deleted_at IS NULL;

-- Now that users exists, attach the audit FK constraints to all earlier
-- tables that declared created_by/updated_by columns. These can't be added
-- in their own migrations because users hadn't been created yet.
DO $$
DECLARE
    t TEXT;
    tables TEXT[] := ARRAY[
        'tenants', 'branding', 'email_config', 'sms_config',
        'services', 'policies', 'apis', 'permissions',
        'identity_providers', 'clients', 'client_uris', 'roles',
        -- Created in 028, immediately before users, so its audit FKs belong here.
        -- It was the only pre-users table with created_by/updated_by that this list
        -- missed, leaving the attribution columns on a keyless-auth trust rule with
        -- no referential integrity.
        'workload_identity_federations'
        -- webhook_endpoints is created AFTER users (075_create_webhook_endpoints_table.go, grouped with
        -- the event tables), so it attaches its own created_by/updated_by FKs there.
    ];
BEGIN
    FOREACH t IN ARRAY tables LOOP
        IF NOT EXISTS (
            SELECT 1 FROM pg_constraint WHERE conname = 'fk_' || t || '_created_by'
        ) THEN
            EXECUTE format(
                'ALTER TABLE %I ADD CONSTRAINT %I FOREIGN KEY (created_by) REFERENCES users(user_id) ON DELETE SET NULL',
                t, 'fk_' || t || '_created_by'
            );
        END IF;
        IF NOT EXISTS (
            SELECT 1 FROM pg_constraint WHERE conname = 'fk_' || t || '_updated_by'
        ) THEN
            EXECUTE format(
                'ALTER TABLE %I ADD CONSTRAINT %I FOREIGN KEY (updated_by) REFERENCES users(user_id) ON DELETE SET NULL',
                t, 'fk_' || t || '_updated_by'
            );
        END IF;
        -- DAT-015: index the audit columns so a user delete's SET NULL is a lookup.
        EXECUTE format('CREATE INDEX IF NOT EXISTS %I ON %I (created_by) WHERE created_by IS NOT NULL',
            'idx_' || t || '_created_by_fk', t);
        EXECUTE format('CREATE INDEX IF NOT EXISTS %I ON %I (updated_by) WHERE updated_by IS NOT NULL',
            'idx_' || t || '_updated_by_fk', t);
    END LOOP;
END$$;

-- Self-referential audit FKs on users (users references itself).
DO $$
BEGIN
    IF NOT EXISTS (
        SELECT 1 FROM pg_constraint WHERE conname = 'fk_users_created_by'
    ) THEN
        ALTER TABLE users ADD CONSTRAINT fk_users_created_by
            FOREIGN KEY (created_by) REFERENCES users(user_id) ON DELETE SET NULL;
    END IF;
    IF NOT EXISTS (
        SELECT 1 FROM pg_constraint WHERE conname = 'fk_users_updated_by'
    ) THEN
        ALTER TABLE users ADD CONSTRAINT fk_users_updated_by
            FOREIGN KEY (updated_by) REFERENCES users(user_id) ON DELETE SET NULL;
    END IF;
END$$;

-- ──────────────────────────────────────────────────────────────────────────
-- MFA denormalization triggers
--
-- users.is_totp_enabled and users.is_webauthn_enabled are denormalized caches
-- read on the hot login path. These trigger functions recompute the flags from
-- the authoritative MFA factor tables so application code can never leave them
-- stale. first_mfa_enrolled_at is set once (on the first-ever enrollment) and
-- never cleared here.
--
-- The functions reference user_mfa_totp_secrets / user_mfa_webauthn_credentials
-- (created in migrations 032/033). PL/pgSQL bodies are parsed lazily at execution
-- time, so defining the functions before those tables exist is safe; the triggers
-- themselves are attached in 032/033 after each table is created.

-- sync_totp_flag: a TOTP secret row exists in a pending (is_enabled=false) state
-- between enrollment-begin and confirm, and enable/disable is an UPDATE (not a
-- row insert/delete). So the flag must track is_enabled=true, and the trigger
-- fires on INSERT/UPDATE/DELETE.
CREATE OR REPLACE FUNCTION sync_totp_flag() RETURNS TRIGGER AS $$
DECLARE
    uid BIGINT := COALESCE(NEW.user_id, OLD.user_id);
    has_totp BOOLEAN;
BEGIN
    SELECT EXISTS(
        SELECT 1 FROM user_mfa_totp_secrets WHERE user_id = uid AND is_enabled = true
    ) INTO has_totp;
    UPDATE users
        SET is_totp_enabled = has_totp,
            first_mfa_enrolled_at = CASE
                WHEN has_totp AND first_mfa_enrolled_at IS NULL THEN now()
                ELSE first_mfa_enrolled_at
            END
        WHERE user_id = uid;
    RETURN COALESCE(NEW, OLD);
END;
$$ LANGUAGE plpgsql;

-- sync_webauthn_flag: WebAuthn credentials have no pending state — a row exists
-- only once fully registered and is deleted on removal — so plain row existence
-- is correct and the trigger fires on INSERT/DELETE.
CREATE OR REPLACE FUNCTION sync_webauthn_flag() RETURNS TRIGGER AS $$
DECLARE
    uid BIGINT := COALESCE(NEW.user_id, OLD.user_id);
    has_webauthn BOOLEAN;
BEGIN
    SELECT EXISTS(
        SELECT 1 FROM user_mfa_webauthn_credentials WHERE user_id = uid
    ) INTO has_webauthn;
    UPDATE users
        SET is_webauthn_enabled = has_webauthn,
            first_mfa_enrolled_at = CASE
                WHEN has_webauthn AND first_mfa_enrolled_at IS NULL THEN now()
                ELSE first_mfa_enrolled_at
            END
        WHERE user_id = uid;
    RETURN COALESCE(NEW, OLD);
END;
$$ LANGUAGE plpgsql;
-- DAT-001: target of the composite (tenant_id, user_id) foreign keys that keep
-- every row referencing this table inside the same tenant.
CREATE UNIQUE INDEX IF NOT EXISTS uq_users_tenant_pk ON users (tenant_id, user_id);

-- DAT-015: every foreign key leads an index, so a parent delete's
-- CASCADE / SET NULL / RESTRICT check is an index lookup, not a scan.
CREATE INDEX IF NOT EXISTS idx_users_created_by_fk ON users (created_by) WHERE created_by IS NOT NULL;
CREATE INDEX IF NOT EXISTS idx_users_updated_by_fk ON users (updated_by) WHERE updated_by IS NOT NULL;
`}
