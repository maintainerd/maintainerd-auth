package migration

// CreateOAuthAuthorizeRequestsTable is the SQL of migration 069.
var CreateOAuthAuthorizeRequestsTable = Migration{`
-- CREATE TABLE
CREATE TABLE IF NOT EXISTS oauth_authorize_requests (
    oauth_authorize_request_id   BIGSERIAL    PRIMARY KEY,
    oauth_authorize_request_uuid UUID         NOT NULL DEFAULT gen_random_uuid() UNIQUE,
    client_id                    BIGINT       NOT NULL,
    tenant_id                    BIGINT       NOT NULL,
    registration_flow_id         BIGINT,
    redirect_uri                 VARCHAR(2048) NOT NULL,
    scope                        TEXT[],
    state                        TEXT,
    nonce                        TEXT,
    response_type                VARCHAR(20)  NOT NULL,
    code_challenge               TEXT,
    code_challenge_method        VARCHAR(10),
    binding_hash                 VARCHAR(64),
    audience                     VARCHAR(512),
    -- dpop_jkt of the request, copied to the code (RFC 9449 §10).
    dpop_jkt                     VARCHAR(43),
    screen_hint                  VARCHAR(20),
    -- OIDC prompt of the request; login/select_account require a login newer
    -- than the request before it can be continued.
    prompt                       VARCHAR(64),
    -- OIDC acr_values and max_age, enforced again when the request resumes.
    acr_values                   VARCHAR(255),
    max_age                      BIGINT,
    status                       VARCHAR(20)  NOT NULL DEFAULT 'pending',
    expires_at                   TIMESTAMPTZ  NOT NULL,
    consumed_at                  TIMESTAMPTZ,
    created_at                   TIMESTAMPTZ  NOT NULL DEFAULT NOW(),
    updated_at                   TIMESTAMPTZ  NOT NULL DEFAULT NOW(),
    deleted_at                   TIMESTAMPTZ
);

-- ADD CONSTRAINTS
DO $$
BEGIN
    IF NOT EXISTS (
        SELECT 1 FROM pg_constraint WHERE conname = 'fk_oauth_authorize_requests_client_id'
    ) THEN
        ALTER TABLE oauth_authorize_requests
            ADD CONSTRAINT fk_oauth_authorize_requests_client_id FOREIGN KEY (tenant_id, client_id)
            REFERENCES clients(tenant_id, client_id) ON DELETE CASCADE;
    END IF;

    IF NOT EXISTS (
        SELECT 1 FROM pg_constraint WHERE conname = 'fk_oauth_authorize_requests_tenant_id'
    ) THEN
        ALTER TABLE oauth_authorize_requests
            ADD CONSTRAINT fk_oauth_authorize_requests_tenant_id FOREIGN KEY (tenant_id)
            REFERENCES tenants(tenant_id) ON DELETE CASCADE;
    END IF;

    IF NOT EXISTS (
        SELECT 1 FROM pg_constraint WHERE conname = 'chk_oauth_authorize_requests_status'
    ) THEN
        ALTER TABLE oauth_authorize_requests ADD CONSTRAINT chk_oauth_authorize_requests_status
            CHECK (status IN ('pending', 'consumed', 'expired', 'error'));
    END IF;

    -- DAT-016: the values validation_authorize.go accepts.
    IF NOT EXISTS (
        SELECT 1 FROM pg_constraint WHERE conname = 'chk_oauth_authorize_requests_response_type'
    ) THEN
        ALTER TABLE oauth_authorize_requests ADD CONSTRAINT chk_oauth_authorize_requests_response_type
            CHECK (response_type IN ('code'));
    END IF;

    IF NOT EXISTS (
        SELECT 1 FROM pg_constraint WHERE conname = 'chk_oauth_authorize_requests_screen_hint'
    ) THEN
        ALTER TABLE oauth_authorize_requests ADD CONSTRAINT chk_oauth_authorize_requests_screen_hint
            CHECK (screen_hint IS NULL OR screen_hint IN ('signup', 'login'));
    END IF;

    IF NOT EXISTS (
        SELECT 1 FROM pg_constraint WHERE conname = 'chk_oauth_authorize_requests_code_challenge_method'
    ) THEN
        ALTER TABLE oauth_authorize_requests ADD CONSTRAINT chk_oauth_authorize_requests_code_challenge_method
            CHECK (code_challenge_method IS NULL OR code_challenge_method IN ('S256'));
    END IF;

    IF NOT EXISTS (
        SELECT 1 FROM pg_constraint WHERE conname = 'fk_oauth_authorize_requests_registration_flow_id'
    ) THEN
        ALTER TABLE oauth_authorize_requests
            ADD CONSTRAINT fk_oauth_authorize_requests_registration_flow_id
            FOREIGN KEY (tenant_id, registration_flow_id)
            REFERENCES registration_flows(tenant_id, registration_flow_id) ON DELETE SET NULL (registration_flow_id);
    END IF;
END$$;

-- ADD INDEXES
CREATE INDEX IF NOT EXISTS idx_oauth_authorize_requests_client_id    ON oauth_authorize_requests (client_id);
CREATE INDEX IF NOT EXISTS idx_oauth_authorize_requests_expires_at   ON oauth_authorize_requests (expires_at);
CREATE INDEX IF NOT EXISTS idx_oauth_authorize_requests_registration_flow_id
    ON oauth_authorize_requests (registration_flow_id) WHERE registration_flow_id IS NOT NULL;

-- DAT-015: every foreign key leads an index, so a parent delete's
-- CASCADE / SET NULL / RESTRICT check is an index lookup, not a scan.
CREATE INDEX IF NOT EXISTS idx_oauth_authorize_requests_tenant_id_fk ON oauth_authorize_requests (tenant_id);
`}
