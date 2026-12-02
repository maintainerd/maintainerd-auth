package migration

import (
	"gorm.io/gorm"
)

func CreateClientAPIsTable(db *gorm.DB) error {
	sql := `
-- CREATE TABLE
CREATE TABLE IF NOT EXISTS client_apis (
    client_api_id   BIGSERIAL PRIMARY KEY,
    client_api_uuid UUID NOT NULL UNIQUE,
    tenant_id       BIGINT NOT NULL,
    client_id       BIGINT NOT NULL,
    api_id          BIGINT NOT NULL,
    created_at      TIMESTAMPTZ NOT NULL DEFAULT now()
);

-- ADD CONSTRAINTS
DO $$
BEGIN
    IF NOT EXISTS (
        SELECT 1 FROM pg_constraint WHERE conname = 'fk_client_apis_client_id'
    ) THEN
        ALTER TABLE client_apis
            ADD CONSTRAINT fk_client_apis_client_id FOREIGN KEY (tenant_id, client_id)
            REFERENCES clients(tenant_id, client_id) ON DELETE CASCADE;
    END IF;

    IF NOT EXISTS (
        SELECT 1 FROM pg_constraint WHERE conname = 'fk_client_apis_api_id'
    ) THEN
        ALTER TABLE client_apis
            ADD CONSTRAINT fk_client_apis_api_id FOREIGN KEY (tenant_id, api_id)
            REFERENCES apis(tenant_id, api_id) ON DELETE CASCADE;
    END IF;

    IF NOT EXISTS (
        SELECT 1 FROM pg_constraint WHERE conname = 'uq_client_apis_client_api'
    ) THEN
        ALTER TABLE client_apis
            ADD CONSTRAINT uq_client_apis_client_api UNIQUE (client_id, api_id);
    END IF;
END$$;

-- ADD INDEXES
CREATE INDEX IF NOT EXISTS idx_client_apis_uuid ON client_apis (client_api_uuid);
CREATE INDEX IF NOT EXISTS idx_client_apis_client_id ON client_apis (client_id);
CREATE INDEX IF NOT EXISTS idx_client_apis_api_id ON client_apis (api_id);
-- DAT-001: target of the composite (tenant_id, client_api_id) foreign keys that keep
-- every row referencing this table inside the same tenant.
CREATE UNIQUE INDEX IF NOT EXISTS uq_client_apis_tenant_pk ON client_apis (tenant_id, client_api_id);
-- DAT-001: a link row has no tenant of its own, so it takes its parent's on
-- insert and the composite foreign keys reject a link whose two sides live in
-- different tenants. Callers never set it.
DROP TRIGGER IF EXISTS trg_client_apis_tenant_id ON client_apis;
CREATE TRIGGER trg_client_apis_tenant_id BEFORE INSERT ON client_apis
    FOR EACH ROW EXECUTE FUNCTION fill_tenant_id_from_parent('clients', 'client_id');
`

	return db.Exec(sql).Error
}
