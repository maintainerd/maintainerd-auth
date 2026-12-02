package migration

import (
	"gorm.io/gorm"
)

func CreateServicePoliciesTable(db *gorm.DB) error {
	sql := `
-- CREATE TABLE
CREATE TABLE IF NOT EXISTS service_policies (
    service_policy_id   BIGSERIAL PRIMARY KEY,
    service_policy_uuid UUID NOT NULL UNIQUE,
    tenant_id           BIGINT NOT NULL,
    service_id          BIGINT NOT NULL,
    policy_id           BIGINT NOT NULL,
    created_at          TIMESTAMPTZ NOT NULL DEFAULT now()
);

-- ADD CONSTRAINTS
DO $$
BEGIN
    IF NOT EXISTS (
        SELECT 1 FROM pg_constraint WHERE conname = 'fk_service_policies_service_id'
    ) THEN
        ALTER TABLE service_policies
            ADD CONSTRAINT fk_service_policies_service_id FOREIGN KEY (tenant_id, service_id)
            REFERENCES services(tenant_id, service_id) ON DELETE CASCADE;
    END IF;

    IF NOT EXISTS (
        SELECT 1 FROM pg_constraint WHERE conname = 'fk_service_policies_policy_id'
    ) THEN
        ALTER TABLE service_policies
            ADD CONSTRAINT fk_service_policies_policy_id FOREIGN KEY (tenant_id, policy_id)
            REFERENCES policies(tenant_id, policy_id) ON DELETE CASCADE;
    END IF;
END$$;

-- ADD INDEXES
CREATE INDEX IF NOT EXISTS idx_service_policies_uuid ON service_policies (service_policy_uuid);
CREATE INDEX IF NOT EXISTS idx_service_policies_service_id ON service_policies (service_id);
CREATE INDEX IF NOT EXISTS idx_service_policies_policy_id ON service_policies (policy_id);
-- DAT-001: fills a link table's tenant_id from one parent row:
--   fill_tenant_id_from_parent('<parent table>', '<fk column, same name as the parent pk>')
-- A missing parent raises foreign_key_violation, as the plain FK did before.
CREATE OR REPLACE FUNCTION fill_tenant_id_from_parent() RETURNS TRIGGER AS $$
BEGIN
    IF NEW.tenant_id IS NULL THEN
        EXECUTE format('SELECT tenant_id FROM %I WHERE %I = $1', TG_ARGV[0], TG_ARGV[1])
            INTO NEW.tenant_id
            USING (to_jsonb(NEW) ->> TG_ARGV[1])::bigint;
        IF NEW.tenant_id IS NULL THEN
            RAISE EXCEPTION 'insert on table "%" references a missing % row', TG_TABLE_NAME, TG_ARGV[0]
                USING ERRCODE = 'foreign_key_violation';
        END IF;
    END IF;
    RETURN NEW;
END;
$$ LANGUAGE plpgsql;
-- DAT-001: a link row has no tenant of its own, so it takes its parent's on
-- insert and the composite foreign keys reject a link whose two sides live in
-- different tenants. Callers never set it.
DROP TRIGGER IF EXISTS trg_service_policies_tenant_id ON service_policies;
CREATE TRIGGER trg_service_policies_tenant_id BEFORE INSERT ON service_policies
    FOR EACH ROW EXECUTE FUNCTION fill_tenant_id_from_parent('services', 'service_id');
`

	return db.Exec(sql).Error
}
