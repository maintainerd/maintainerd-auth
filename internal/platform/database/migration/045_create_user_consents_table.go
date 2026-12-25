package migration

// CreateUserConsentsTable is the SQL of migration 045.
var CreateUserConsentsTable = Migration{`
CREATE TABLE IF NOT EXISTS user_consents (
    user_consent_id   BIGSERIAL    PRIMARY KEY,
    user_consent_uuid UUID         NOT NULL UNIQUE DEFAULT gen_random_uuid(),
    user_id           BIGINT       NOT NULL,
    tenant_id         BIGINT       NOT NULL,
    consent_type      VARCHAR(50)  NOT NULL,
    policy_version    VARCHAR(50)  NOT NULL,
    accepted          BOOLEAN      NOT NULL,
    ip_address        INET,
    user_agent        TEXT,
    -- Who wrote the row when it is not the subject (an admin withdrawal). NULL
    -- means the subject. ip_address/user_agent are the writer's (IDP-031).
    actor_user_id     BIGINT,
    created_at        TIMESTAMPTZ  NOT NULL DEFAULT now(),
    CONSTRAINT fk_user_consents_user FOREIGN KEY (tenant_id, user_id)
        REFERENCES users(tenant_id, user_id) ON DELETE CASCADE,
    CONSTRAINT fk_user_consents_tenant FOREIGN KEY (tenant_id)
        REFERENCES tenants(tenant_id) ON DELETE CASCADE,
    CONSTRAINT chk_user_consents_type CHECK (consent_type IN (
        'terms_of_service', 'privacy_policy', 'data_processing'
    ))
);
CREATE INDEX IF NOT EXISTS idx_user_consents_user_id ON user_consents (user_id);
CREATE INDEX IF NOT EXISTS idx_user_consents_user_type ON user_consents (user_id, consent_type, created_at DESC);
CREATE INDEX IF NOT EXISTS idx_user_consents_created_at ON user_consents (created_at);
-- The ledger is append-only: a grant after a withdrawal of the same type and
-- version is a new accepted row, so there is no unique index on the accepted
-- rows (IDP-048). A repeated grant is made idempotent by the service, which
-- looks at the newest row of that type before it inserts.

-- DAT-015: every foreign key leads an index, so a parent delete's
-- CASCADE / SET NULL / RESTRICT check is an index lookup, not a scan.
CREATE INDEX IF NOT EXISTS idx_user_consents_tenant_id_fk ON user_consents (tenant_id);
`}
