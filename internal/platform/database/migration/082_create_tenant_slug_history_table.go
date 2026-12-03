package migration

import "gorm.io/gorm"

// CreateTenantSlugHistoryTable creates tenant_slug_history, the tombstones of
// tenant slugs released by a rename or a delete (MTN-018). A released slug is
// the old subdomain of a tenant's login and console pages, so another tenant
// may not take it during the reservation period (tenant.SlugReservationPeriod).
// The tenant that released it may take it back. The tenant retention job
// deletes expired rows; a purged tenant's rows go with it.
func CreateTenantSlugHistoryTable(db *gorm.DB) error {
	return db.Exec(`
CREATE TABLE IF NOT EXISTS tenant_slug_history (
    tenant_slug_history_id BIGSERIAL   PRIMARY KEY,
    slug                   VARCHAR(63) NOT NULL,
    tenant_id              BIGINT      NOT NULL,
    released_at            TIMESTAMPTZ NOT NULL DEFAULT now(),
    CONSTRAINT fk_tenant_slug_history_tenant FOREIGN KEY (tenant_id)
        REFERENCES tenants(tenant_id) ON DELETE CASCADE
);

CREATE INDEX IF NOT EXISTS idx_tenant_slug_history_slug
    ON tenant_slug_history (slug, released_at DESC);
-- DAT-015: every foreign key leads an index.
CREATE INDEX IF NOT EXISTS idx_tenant_slug_history_tenant_id_fk
    ON tenant_slug_history (tenant_id);
`).Error
}
