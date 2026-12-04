package runner_test

import "testing"

// TestPermissionNamesAreUniquePerService (IAM-003): a permission name is unique
// inside its service (two services may share one), and the database holds it
// against concurrent creates and API moves that the service-layer pre-checks
// cannot close. Opt-in via MIGCHECK_DSN.
func TestPermissionNamesAreUniquePerService(t *testing.T) {
	db := freshMigratedDB(t)
	exec := func(sql string, args ...any) error {
		t.Helper()
		tx := db.Begin()
		defer tx.Rollback()
		if err := tx.Exec(sql, args...).Error; err != nil {
			return err
		}
		return tx.Commit().Error
	}
	id := func(sql string, args ...any) int64 {
		t.Helper()
		var v int64
		if err := db.Raw(sql, args...).Scan(&v).Error; err != nil || v == 0 {
			t.Fatalf("%s: %v", sql, err)
		}
		return v
	}
	serviceOf := func(apiID int64) int64 {
		t.Helper()
		var v int64
		if err := db.Raw(`SELECT service_id FROM permissions WHERE api_id = ?`, apiID).Scan(&v).Error; err != nil {
			t.Fatal(err)
		}
		return v
	}
	tenant := id(`INSERT INTO tenants (tenant_uuid, name) VALUES (gen_random_uuid(), 'perm-svc') RETURNING tenant_id`)
	service := func(name string) int64 {
		return id(`INSERT INTO services (service_uuid, tenant_id, name, display_name, version) VALUES (gen_random_uuid(), ?, ?, ?, '1') RETURNING service_id`, tenant, name, name)
	}
	api := func(name string, serviceID int64) int64 {
		return id(`INSERT INTO apis (api_uuid, tenant_id, service_id, name, display_name, identifier)
			VALUES (gen_random_uuid(), ?, ?, ?, ?, ?) RETURNING api_id`, tenant, serviceID, name, name, "https://"+name)
	}
	perm := func(apiID int64, name string) error {
		return exec(`INSERT INTO permissions (permission_uuid, tenant_id, api_id, name) VALUES (gen_random_uuid(), ?, ?, ?)`, tenant, apiID, name)
	}
	core, product, spare := service("core"), service("product"), service("spare")
	coreA, coreB, productA := api("core-a", core), api("core-b", core), api("product-a", product)

	if err := perm(coreA, "users:read:all"); err != nil {
		t.Fatal(err)
	}
	if err := perm(productA, "users:read:all"); err != nil {
		t.Fatalf("another service may define the same name: %v", err)
	}
	if err := perm(coreB, "users:read:all"); err == nil {
		t.Error("a second API of the same service defined the same name")
	}
	if err := exec(`UPDATE apis SET service_id = ? WHERE api_id = ?`, core, productA); err == nil {
		t.Error("moving an API created a duplicate name inside the target service")
	}
	// The column is derived from the API; a direct write cannot detach it.
	if err := exec(`UPDATE permissions SET service_id = ? WHERE api_id = ?`, spare, coreA); err != nil {
		t.Fatal(err)
	}
	if got := serviceOf(coreA); got != core {
		t.Errorf("permissions.service_id is not derived from its API: got %d, want %d", got, core)
	}

	// A clean move carries the API's permissions to the new service.
	if err := exec(`UPDATE apis SET service_id = ? WHERE api_id = ?`, spare, productA); err != nil {
		t.Fatal(err)
	}
	if got := serviceOf(productA); got != spare {
		t.Errorf("a moved API's permissions stayed in the old service: got %d, want %d", got, spare)
	}
	// A soft-deleted permission frees its name.
	if err := exec(`UPDATE permissions SET deleted_at = now() WHERE api_id = ?`, coreA); err != nil {
		t.Fatal(err)
	}
	if err := perm(coreB, "users:read:all"); err != nil {
		t.Errorf("a soft-deleted permission still holds its name: %v", err)
	}
}
