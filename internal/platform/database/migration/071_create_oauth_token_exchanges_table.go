package migration

// CreateOAuthTokenExchangesTable is the SQL of migration 071.
var CreateOAuthTokenExchangesTable = Migration{`
CREATE TABLE IF NOT EXISTS oauth_token_exchanges (
    oauth_token_exchange_id     BIGSERIAL    PRIMARY KEY,
    oauth_token_exchange_uuid   UUID         NOT NULL UNIQUE DEFAULT gen_random_uuid(),
    tenant_id                   BIGINT       NOT NULL REFERENCES tenants(tenant_id) ON DELETE CASCADE,
    actor_client_id             BIGINT       NOT NULL REFERENCES clients(client_id) ON DELETE CASCADE,
    subject_token_type          VARCHAR(100) NOT NULL,
    requested_token_type        VARCHAR(100) NOT NULL,
    subject_user_id             BIGINT       REFERENCES users(user_id) ON DELETE SET NULL,
    subject_client_id           BIGINT       REFERENCES clients(client_id) ON DELETE SET NULL,
    issued_jti                  VARCHAR(255),
    exchange_type               VARCHAR(20)  NOT NULL,
    scope                       TEXT[]       NOT NULL DEFAULT '{}',
    ip_address                  INET,
    created_at                  TIMESTAMPTZ  NOT NULL DEFAULT now(),
    CONSTRAINT chk_oauth_token_exchanges_type CHECK (exchange_type IN ('impersonation', 'delegation')),
    -- DAT-016: RFC 8693 token type URIs the exchange accepts.
    CONSTRAINT chk_oauth_token_exchanges_subject_token_type CHECK (subject_token_type IN (
        'urn:ietf:params:oauth:token-type:access_token', 'urn:ietf:params:oauth:token-type:refresh_token',
        'urn:ietf:params:oauth:token-type:id_token', 'urn:ietf:params:oauth:token-type:jwt'
    )),
    CONSTRAINT chk_oauth_token_exchanges_requested_token_type CHECK (requested_token_type IN (
        'urn:ietf:params:oauth:token-type:access_token', 'urn:ietf:params:oauth:token-type:refresh_token',
        'urn:ietf:params:oauth:token-type:id_token', 'urn:ietf:params:oauth:token-type:jwt'
    ))
);
CREATE INDEX IF NOT EXISTS idx_oauth_token_exchanges_tenant_created
    ON oauth_token_exchanges (tenant_id, created_at DESC);
CREATE INDEX IF NOT EXISTS idx_oauth_token_exchanges_actor_client
    ON oauth_token_exchanges (actor_client_id, created_at DESC);
CREATE INDEX IF NOT EXISTS idx_oauth_token_exchanges_subject_user
    ON oauth_token_exchanges (subject_user_id, created_at DESC) WHERE subject_user_id IS NOT NULL;

-- The tenant purge (tenant/retention.go) sets the GUC so the cascade can delete
-- these rows and null subject_user_id / subject_client_id (DAT-006).
CREATE OR REPLACE FUNCTION prevent_oauth_token_exchanges_mutation() RETURNS TRIGGER AS $$
BEGIN
    IF COALESCE(current_setting('maintainerd.allow_oauth_token_exchange_delete', true), '') = 'tenant_delete' THEN
        RETURN COALESCE(NEW, OLD);
    END IF;
    -- History retention (auditlog.PurgeExpiredHistory) may only DELETE (DAT-010).
    IF TG_OP = 'DELETE' AND COALESCE(current_setting('maintainerd.allow_oauth_token_exchange_delete', true), '') = 'retention' THEN
        RETURN OLD;
    END IF;
    RAISE EXCEPTION 'oauth_token_exchanges rows are immutable';
END;
$$ LANGUAGE plpgsql;

DROP TRIGGER IF EXISTS trg_oauth_token_exchanges_immutable ON oauth_token_exchanges;
CREATE TRIGGER trg_oauth_token_exchanges_immutable
    BEFORE UPDATE OR DELETE ON oauth_token_exchanges
    FOR EACH ROW EXECUTE FUNCTION prevent_oauth_token_exchanges_mutation();

-- DAT-015: every foreign key leads an index, so a parent delete's
-- CASCADE / SET NULL / RESTRICT check is an index lookup, not a scan.
CREATE INDEX IF NOT EXISTS idx_oauth_token_exchanges_subject_client_id_fk ON oauth_token_exchanges (subject_client_id) WHERE subject_client_id IS NOT NULL;
`}
