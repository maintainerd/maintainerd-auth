package migration

// CreateOAuthTokenRevocationsTable is the SQL of migration 070.
var CreateOAuthTokenRevocationsTable = Migration{`
CREATE TABLE IF NOT EXISTS oauth_token_revocations (
    oauth_token_revocation_id   BIGSERIAL    PRIMARY KEY,
    oauth_token_revocation_uuid UUID         NOT NULL UNIQUE DEFAULT gen_random_uuid(),
    tenant_id                   BIGINT       NOT NULL REFERENCES tenants(tenant_id) ON DELETE CASCADE,
    jti                         VARCHAR(255) NOT NULL,
    token_type                  VARCHAR(20)  NOT NULL DEFAULT 'access_token',
    revoked_by_user_id          BIGINT       REFERENCES users(user_id) ON DELETE SET NULL,
    revoked_by_client_id        BIGINT       REFERENCES clients(client_id) ON DELETE SET NULL,
    reason                      VARCHAR(100) NOT NULL DEFAULT 'logout',
    expires_at                  TIMESTAMPTZ  NOT NULL,
    created_at                  TIMESTAMPTZ  NOT NULL DEFAULT now(),
    CONSTRAINT uq_oauth_token_revocations_jti UNIQUE (jti),
    CONSTRAINT chk_oauth_token_revocations_type CHECK (token_type IN ('access_token', 'id_token')),
    CONSTRAINT chk_oauth_token_revocations_reason CHECK (reason IN ('logout', 'password_change', 'admin_revoke', 'security_event'))
);
CREATE INDEX IF NOT EXISTS idx_oauth_token_revocations_tenant_jti
    ON oauth_token_revocations (tenant_id, jti);
CREATE INDEX IF NOT EXISTS idx_oauth_token_revocations_expires_at
    ON oauth_token_revocations (expires_at);

-- DAT-015: every foreign key leads an index, so a parent delete's
-- CASCADE / SET NULL / RESTRICT check is an index lookup, not a scan.
CREATE INDEX IF NOT EXISTS idx_oauth_token_revocations_revoked_by_client_id_fk ON oauth_token_revocations (revoked_by_client_id) WHERE revoked_by_client_id IS NOT NULL;
CREATE INDEX IF NOT EXISTS idx_oauth_token_revocations_revoked_by_user_id_fk ON oauth_token_revocations (revoked_by_user_id) WHERE revoked_by_user_id IS NOT NULL;
`}
