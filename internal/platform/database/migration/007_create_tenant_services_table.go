package migration

// CreateTenantServicesTable is a no-op: tenant_services was determined to be redundant with services.tenant_id.
// Every service is tenant-scoped via services.tenant_id NOT NULL; there is
// no cross-tenant service sharing. This migration intentionally creates nothing.
var CreateTenantServicesTable = Migration{}
