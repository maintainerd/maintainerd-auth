package migration

// CreateOAuthDPoPNoncesTable is the SQL of migration 072.
var CreateOAuthDPoPNoncesTable = Migration{`
CREATE TABLE IF NOT EXISTS oauth_dpop_nonces (
    oauth_dpop_nonce_id     BIGSERIAL    PRIMARY KEY,
    oauth_dpop_nonce_uuid   UUID         NOT NULL UNIQUE DEFAULT gen_random_uuid(),
    tenant_id               BIGINT       NOT NULL REFERENCES tenants(tenant_id) ON DELETE CASCADE,
    client_id               BIGINT       NOT NULL,
    CONSTRAINT oauth_dpop_nonces_client_id_fkey FOREIGN KEY (tenant_id, client_id)
        REFERENCES clients(tenant_id, client_id) ON DELETE CASCADE,
    nonce                   VARCHAR(512) NOT NULL UNIQUE,
    used_at                 TIMESTAMPTZ,
    expires_at              TIMESTAMPTZ  NOT NULL,
    created_at              TIMESTAMPTZ  NOT NULL DEFAULT now()
);

CREATE INDEX IF NOT EXISTS idx_oauth_dpop_nonces_nonce
    ON oauth_dpop_nonces (nonce) WHERE used_at IS NULL;
CREATE INDEX IF NOT EXISTS idx_oauth_dpop_nonces_expires_at
    ON oauth_dpop_nonces (expires_at) WHERE used_at IS NULL;
CREATE INDEX IF NOT EXISTS idx_oauth_dpop_nonces_client
    ON oauth_dpop_nonces (client_id, expires_at);

-- DAT-015: every foreign key leads an index, so a parent delete's
-- CASCADE / SET NULL / RESTRICT check is an index lookup, not a scan.
CREATE INDEX IF NOT EXISTS idx_oauth_dpop_nonces_tenant_id_fk ON oauth_dpop_nonces (tenant_id);
`}
