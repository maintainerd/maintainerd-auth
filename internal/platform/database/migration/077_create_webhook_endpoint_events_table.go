package migration

import (
	"gorm.io/gorm"
)

// CreateWebhookEndpointEventsTable creates the M:N junction for
// webhook endpoint ↔ event type subscriptions.
func CreateWebhookEndpointEventsTable(db *gorm.DB) error {
	sql := `
-- CREATE TABLE
CREATE TABLE IF NOT EXISTS webhook_endpoint_events (
    webhook_endpoint_event_id   BIGSERIAL PRIMARY KEY,
    webhook_endpoint_event_uuid UUID NOT NULL UNIQUE DEFAULT gen_random_uuid(),
    tenant_id                   BIGINT NOT NULL,
    webhook_endpoint_id         BIGINT NOT NULL,
    event_type_id               BIGINT NOT NULL,
    created_at                  TIMESTAMPTZ NOT NULL DEFAULT now(),
    UNIQUE (webhook_endpoint_id, event_type_id)
);

-- ADD CONSTRAINTS
DO $$
BEGIN
    IF NOT EXISTS (
        SELECT 1 FROM pg_constraint WHERE conname = 'fk_webhook_endpoint_events_webhook_endpoint_id'
    ) THEN
        ALTER TABLE webhook_endpoint_events
            ADD CONSTRAINT fk_webhook_endpoint_events_webhook_endpoint_id FOREIGN KEY (tenant_id, webhook_endpoint_id)
            REFERENCES webhook_endpoints(tenant_id, webhook_endpoint_id) ON DELETE CASCADE;
    END IF;

    IF NOT EXISTS (
        SELECT 1 FROM pg_constraint WHERE conname = 'fk_webhook_endpoint_events_event_type_id'
    ) THEN
        ALTER TABLE webhook_endpoint_events
            ADD CONSTRAINT fk_webhook_endpoint_events_event_type_id FOREIGN KEY (tenant_id, event_type_id)
            REFERENCES event_types(tenant_id, event_type_id) ON DELETE CASCADE;
    END IF;
END$$;

-- CREATE INDEXES
CREATE INDEX IF NOT EXISTS idx_webhook_endpoint_events_uuid ON webhook_endpoint_events (webhook_endpoint_event_uuid);
CREATE INDEX IF NOT EXISTS idx_webhook_endpoint_events_webhook_endpoint_id ON webhook_endpoint_events (webhook_endpoint_id);
CREATE INDEX IF NOT EXISTS idx_webhook_endpoint_events_event_type_id ON webhook_endpoint_events (event_type_id);
-- DAT-001: a link row has no tenant of its own, so it takes its parent's on
-- insert and the composite foreign keys reject a link whose two sides live in
-- different tenants. Callers never set it.
DROP TRIGGER IF EXISTS trg_webhook_endpoint_events_tenant_id ON webhook_endpoint_events;
CREATE TRIGGER trg_webhook_endpoint_events_tenant_id BEFORE INSERT ON webhook_endpoint_events
    FOR EACH ROW EXECUTE FUNCTION fill_tenant_id_from_parent('webhook_endpoints', 'webhook_endpoint_id');
`

	return db.Exec(sql).Error
}
