package runner_test

import (
	"testing"
)

// TestRootTenantIsImmutableInTheSchema (MTN-011) drives raw SQL at a freshly
// migrated Postgres, so no Go guard runs: the tenants trigger and the singleton
// index alone must hold the root's identity and status. Opt-in via MIGCHECK_DSN.
func TestRootTenantIsImmutableInTheSchema(t *testing.T) {
	db := freshMigratedDB(t)
	exec := func(sql string, args ...any) error {
		t.Helper()
		// One transaction per statement, so one refusal does not abort the rest.
		tx := db.Begin()
		defer tx.Rollback()
		if err := tx.Exec(sql, args...).Error; err != nil {
			return err
		}
		return tx.Commit().Error
	}
	mustExec := func(sql string, args ...any) {
		t.Helper()
		if err := exec(sql, args...); err != nil {
			t.Fatalf("%s: %v", sql, err)
		}
	}

	// Setup creates the root pending (setup.CreateTenant).
	mustExec(`INSERT INTO tenants (tenant_uuid, name, status, is_system) VALUES (gen_random_uuid(), 'system', 'pending', TRUE)`)
	mustExec(`INSERT INTO tenants (tenant_uuid, name) VALUES (gen_random_uuid(), 'acme')`)

	// While pending, only activation may move the status.
	for _, q := range []string{
		`UPDATE tenants SET status = 'suspended' WHERE is_system`,
		`UPDATE tenants SET status = 'inactive' WHERE is_system`,
	} {
		if err := exec(q); err == nil {
			t.Errorf("pending root accepted: %s", q)
		}
	}
	// Setup's one allowed transition (CreateAdmin / CompleteSetup).
	mustExec(`UPDATE tenants SET status = 'active' WHERE is_system`)

	for _, q := range []string{
		`UPDATE tenants SET name = 'x' WHERE is_system`,
		`UPDATE tenants SET tenant_uuid = gen_random_uuid() WHERE is_system`,
		`UPDATE tenants SET tenant_id = tenant_id + 1000 WHERE is_system`,
		`UPDATE tenants SET is_system = FALSE WHERE is_system`,
		`UPDATE tenants SET status = 'suspended' WHERE is_system`,
		`UPDATE tenants SET status = 'inactive' WHERE is_system`,
		`UPDATE tenants SET status = 'pending' WHERE is_system`, // would reopen setup (TEN-004)
		`UPDATE tenants SET deleted_at = now() WHERE is_system`,
		`DELETE FROM tenants WHERE is_system`,
		`UPDATE tenants SET is_system = TRUE WHERE name = 'acme'`,
		`INSERT INTO tenants (tenant_uuid, name, is_system) VALUES (gen_random_uuid(), 'second-root', TRUE)`,
	} {
		if err := exec(q); err == nil {
			t.Errorf("schema accepted: %s", q)
		}
	}

	// The singleton index alone also holds once the root is soft-deleted: with
	// the trigger switched off, the second root is still refused.
	tx := db.Begin()
	for _, q := range []string{
		`ALTER TABLE tenants DISABLE TRIGGER trg_tenants_protect_system`,
		`UPDATE tenants SET deleted_at = now() WHERE is_system`,
	} {
		if err := tx.Exec(q).Error; err != nil {
			tx.Rollback()
			t.Fatalf("%s: %v", q, err)
		}
	}
	if err := tx.Exec(`INSERT INTO tenants (tenant_uuid, name, is_system) VALUES (gen_random_uuid(), 'second-root', TRUE)`).Error; err == nil {
		t.Error("a second root was accepted while the first is soft-deleted")
	}
	tx.Rollback()

	// Still editable on the root: presentation fields and the setup-time no-op
	// save GORM's Save issues (every column rewritten with its own value).
	mustExec(`UPDATE tenants SET display_name = 'Platform', description = 'IT', metadata = '{"k":1}', updated_at = now() WHERE is_system`)
	mustExec(`UPDATE tenants SET status = status, name = name, is_system = is_system WHERE is_system`)

	// A regular tenant keeps its full lifecycle.
	mustExec(`UPDATE tenants SET name = 'acme2', status = 'suspended' WHERE name = 'acme'`)
	mustExec(`UPDATE tenants SET deleted_at = now() WHERE name = 'acme2'`)
	mustExec(`DELETE FROM tenants WHERE name = 'acme2'`)

	var root struct {
		Name     string
		Status   string
		IsSystem bool
		Deleted  bool
	}
	if err := db.Raw(`SELECT name, status, is_system, deleted_at IS NOT NULL AS deleted FROM tenants WHERE is_system`).Scan(&root).Error; err != nil {
		t.Fatal(err)
	}
	if root.Name != "system" || root.Status != "active" || !root.IsSystem || root.Deleted {
		t.Fatalf("root row changed: %+v", root)
	}
}
