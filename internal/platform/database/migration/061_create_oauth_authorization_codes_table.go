package migration

// CreateOAuthAuthorizationCodesTable creates the oauth_authorization_codes
// table which stores pending authorization codes. Codes are short-lived
// (10 minutes), single-use, and bound to a PKCE challenge.
var CreateOAuthAuthorizationCodesTable = Migration{`
-- CREATE TABLE
CREATE TABLE IF NOT EXISTS oauth_authorization_codes (
    oauth_authorization_code_id   BIGSERIAL     PRIMARY KEY,
    oauth_authorization_code_uuid UUID          NOT NULL DEFAULT gen_random_uuid() UNIQUE,
    code_hash                     TEXT          NOT NULL UNIQUE,
    client_id                     BIGINT        NOT NULL,
    user_id                       BIGINT        NOT NULL,
    tenant_id                     BIGINT        NOT NULL,
    redirect_uri                 VARCHAR(2048) NOT NULL,
    scope                         TEXT[]        NOT NULL DEFAULT '{}',
    state                         TEXT,
    nonce                         TEXT,
    code_challenge                TEXT          NOT NULL,
    code_challenge_method         VARCHAR(10)   NOT NULL DEFAULT 'S256',
    audience                      VARCHAR(512),
    -- RFC 9449 §10: the only DPoP key the code may be redeemed with.
    dpop_jkt                      VARCHAR(43),
    -- The user_sessions row this code was authorized from, carried so the minted
    -- tokens can be stamped with a sid claim. Without it an OAuth token is not
    -- attributable to a session, and logout cannot revoke just that session — it
    -- has to revoke all of them or none. NULL only when the authorize request
    -- carried no session.
    user_session_uuid             UUID,
    used                          BOOLEAN       NOT NULL DEFAULT FALSE,
    used_at                       TIMESTAMPTZ,
    expires_at                    TIMESTAMPTZ   NOT NULL,
    created_at                    TIMESTAMPTZ   NOT NULL DEFAULT NOW(),

    CONSTRAINT chk_oauth_auth_code_method CHECK (code_challenge_method IN ('S256'))
);

-- ADD CONSTRAINTS (FOREIGN KEYS)
DO $$
BEGIN
    IF NOT EXISTS (
        SELECT 1 FROM pg_constraint WHERE conname = 'fk_oauth_auth_codes_client_id'
    ) THEN
        ALTER TABLE oauth_authorization_codes
            ADD CONSTRAINT fk_oauth_auth_codes_client_id FOREIGN KEY (tenant_id, client_id)
            REFERENCES clients(tenant_id, client_id) ON DELETE CASCADE;
    END IF;

    IF NOT EXISTS (
        SELECT 1 FROM pg_constraint WHERE conname = 'fk_oauth_auth_codes_user_id'
    ) THEN
        ALTER TABLE oauth_authorization_codes
            ADD CONSTRAINT fk_oauth_auth_codes_user_id FOREIGN KEY (tenant_id, user_id)
            REFERENCES users(tenant_id, user_id) ON DELETE CASCADE;
    END IF;

    IF NOT EXISTS (
        SELECT 1 FROM pg_constraint WHERE conname = 'fk_oauth_auth_codes_tenant_id'
    ) THEN
        ALTER TABLE oauth_authorization_codes
            ADD CONSTRAINT fk_oauth_auth_codes_tenant_id FOREIGN KEY (tenant_id)
            REFERENCES tenants(tenant_id) ON DELETE CASCADE;
    END IF;
END$$;

-- ADD INDEXES
CREATE INDEX IF NOT EXISTS idx_oauth_auth_codes_expires ON oauth_authorization_codes (expires_at);
CREATE INDEX IF NOT EXISTS idx_oauth_auth_codes_user_id ON oauth_authorization_codes (user_id);
CREATE INDEX IF NOT EXISTS idx_oauth_auth_codes_client_user ON oauth_authorization_codes (client_id, user_id);

-- DAT-015: every foreign key leads an index, so a parent delete's
-- CASCADE / SET NULL / RESTRICT check is an index lookup, not a scan.
CREATE INDEX IF NOT EXISTS idx_oauth_authorization_codes_tenant_id_fk ON oauth_authorization_codes (tenant_id);
`}
