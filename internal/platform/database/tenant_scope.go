package database

import "gorm.io/gorm"

// TenantScope is the one way a repository scopes a tenant-owned table to a
// tenant (R3 in tickets/13-multi-tenancy/TARGET-MODEL.md):
//
//	r.DB().Scopes(database.TenantScope(tenantID)).Where("x_uuid = ?", id).First(&x)
//
// GORM applies scopes when the statement runs, after every chained Where, so
// the tenant condition is always the last one. tests/arch fails on an exported
// method of a tenant-owned repository that neither calls it nor is allowlisted.
// A row hidden by the scope is a miss: callers answer 404, never 403.
func TenantScope(tenantID int64) func(*gorm.DB) *gorm.DB {
	return func(db *gorm.DB) *gorm.DB {
		return db.Where("tenant_id = ?", tenantID)
	}
}

// TenantScopeOn is TenantScope for a query that joins another tenant-owned
// table, where the bare column would be ambiguous. table is a constant from
// the repository, never request input.
func TenantScopeOn(table string, tenantID int64) func(*gorm.DB) *gorm.DB {
	return func(db *gorm.DB) *gorm.DB {
		return db.Where(table+".tenant_id = ?", tenantID)
	}
}
