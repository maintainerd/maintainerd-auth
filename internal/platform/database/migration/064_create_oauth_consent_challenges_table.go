package migration

// CreateOAuthConsentChallengesTable creates the oauth_consent_challenges table
// which stores pending consent challenges. Created when the authorization
// endpoint determines consent is needed, consumed when the frontend submits
// the user's decision. Short-lived (10 minutes).
var CreateOAuthConsentChallengesTable = Migration{`
-- CREATE TABLE
CREATE TABLE IF NOT EXISTS oauth_consent_challenges (
    oauth_consent_challenge_id   BIGSERIAL     PRIMARY KEY,
    oauth_consent_challenge_uuid UUID          NOT NULL DEFAULT gen_random_uuid() UNIQUE,
    client_id                    BIGINT        NOT NULL,
    user_id                      BIGINT        NOT NULL,
    tenant_id                    BIGINT        NOT NULL,
    redirect_uri                 VARCHAR(2048) NOT NULL,
    scope                        TEXT[]        NOT NULL DEFAULT '{}',
    state                        TEXT,
    nonce                        TEXT,
    code_challenge               TEXT          NOT NULL,
    code_challenge_method        VARCHAR(10)   NOT NULL DEFAULT 'S256',
    audience                     VARCHAR(512),
    -- dpop_jkt of the request, copied to the code (RFC 9449 §10).
    dpop_jkt                     VARCHAR(43),
    response_type                VARCHAR(10)   NOT NULL DEFAULT 'code',
    expires_at                   TIMESTAMPTZ   NOT NULL,
    created_at                   TIMESTAMPTZ   NOT NULL DEFAULT NOW(),

    CONSTRAINT chk_oauth_consent_challenge_method CHECK (code_challenge_method IN ('S256')),
    -- DAT-016: only the authorization code flow is supported.
    CONSTRAINT chk_oauth_consent_challenges_response_type CHECK (response_type IN ('code'))
);

-- ADD CONSTRAINTS (FOREIGN KEYS)
DO $$
BEGIN
    IF NOT EXISTS (
        SELECT 1 FROM pg_constraint WHERE conname = 'fk_oauth_consent_challenges_client_id'
    ) THEN
        ALTER TABLE oauth_consent_challenges
            ADD CONSTRAINT fk_oauth_consent_challenges_client_id FOREIGN KEY (tenant_id, client_id)
            REFERENCES clients(tenant_id, client_id) ON DELETE CASCADE;
    END IF;

    IF NOT EXISTS (
        SELECT 1 FROM pg_constraint WHERE conname = 'fk_oauth_consent_challenges_user_id'
    ) THEN
        ALTER TABLE oauth_consent_challenges
            ADD CONSTRAINT fk_oauth_consent_challenges_user_id FOREIGN KEY (tenant_id, user_id)
            REFERENCES users(tenant_id, user_id) ON DELETE CASCADE;
    END IF;

    IF NOT EXISTS (
        SELECT 1 FROM pg_constraint WHERE conname = 'fk_oauth_consent_challenges_tenant_id'
    ) THEN
        ALTER TABLE oauth_consent_challenges
            ADD CONSTRAINT fk_oauth_consent_challenges_tenant_id FOREIGN KEY (tenant_id)
            REFERENCES tenants(tenant_id) ON DELETE CASCADE;
    END IF;
END$$;

-- ADD INDEXES
CREATE INDEX IF NOT EXISTS idx_oauth_consent_challenges_expires ON oauth_consent_challenges (expires_at);

-- DAT-015: every foreign key leads an index, so a parent delete's
-- CASCADE / SET NULL / RESTRICT check is an index lookup, not a scan.
CREATE INDEX IF NOT EXISTS idx_oauth_consent_challenges_client_id_fk ON oauth_consent_challenges (client_id);
CREATE INDEX IF NOT EXISTS idx_oauth_consent_challenges_tenant_id_fk ON oauth_consent_challenges (tenant_id);
CREATE INDEX IF NOT EXISTS idx_oauth_consent_challenges_user_id_fk ON oauth_consent_challenges (user_id);
`}
