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

// TestRootTenantOwnerIsFixedInTheSchema (MTN-011): the root tenant's owner is
// set by setup and never changes, so raw SQL cannot demote, re-point,
// soft-delete or delete that membership row (nor cascade it away by deleting
// the owner's account). A regular tenant's owner row keeps its lifecycle.
func TestRootTenantOwnerIsFixedInTheSchema(t *testing.T) {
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
	mustExec := func(sql string, args ...any) {
		t.Helper()
		if err := exec(sql, args...); err != nil {
			t.Fatalf("%s: %v", sql, err)
		}
	}

	mustExec(`INSERT INTO tenants (tenant_uuid, name, status, is_system) VALUES (gen_random_uuid(), 'system', 'active', TRUE)`)
	mustExec(`INSERT INTO tenants (tenant_uuid, name) VALUES (gen_random_uuid(), 'acme')`)
	for _, u := range []struct{ name, tenant string }{{"root-owner", "system"}, {"root-member", "system"}, {"root-other", "system"}, {"acme-owner", "acme"}, {"acme-member", "acme"}} {
		mustExec(`INSERT INTO users (user_uuid, tenant_id, username) SELECT gen_random_uuid(), tenant_id, ? FROM tenants WHERE name = ?`, u.name, u.tenant)
	}
	member := func(user, role string) {
		mustExec(`INSERT INTO tenant_members (tenant_member_uuid, tenant_id, user_id, role)
			SELECT gen_random_uuid(), tenant_id, user_id, ? FROM users WHERE username = ?`, role, user)
	}
	member("root-owner", "owner")
	member("root-member", "member")
	member("acme-owner", "owner")
	member("acme-member", "member")

	const rootOwner = `tenant_id = (SELECT tenant_id FROM tenants WHERE is_system) AND role = 'owner'`
	for _, q := range []string{
		`UPDATE tenant_members SET role = 'member' WHERE ` + rootOwner,
		`UPDATE tenant_members SET user_id = (SELECT user_id FROM users WHERE username = 'root-other') WHERE ` + rootOwner,
		`UPDATE tenant_members SET deleted_at = now() WHERE ` + rootOwner,
		`DELETE FROM tenant_members WHERE ` + rootOwner,
		`DELETE FROM users WHERE username = 'root-owner'`, // cascades to the owner row
	} {
		if err := exec(q); err == nil {
			t.Errorf("schema accepted: %s", q)
		}
	}

	// Still allowed: bookkeeping on the root owner row, and the root's other members.
	mustExec(`UPDATE tenant_members SET updated_at = now() WHERE ` + rootOwner)
	mustExec(`UPDATE tenant_members SET role = 'admin' WHERE user_id = (SELECT user_id FROM users WHERE username = 'root-member')`)
	mustExec(`DELETE FROM tenant_members WHERE user_id = (SELECT user_id FROM users WHERE username = 'root-member')`)
	// A regular tenant's owner transfers and is removed as before.
	mustExec(`UPDATE tenant_members SET role = 'member' WHERE user_id = (SELECT user_id FROM users WHERE username = 'acme-owner')`)
	mustExec(`UPDATE tenant_members SET role = 'owner' WHERE user_id = (SELECT user_id FROM users WHERE username = 'acme-member')`)
	mustExec(`DELETE FROM users WHERE username = 'acme-member'`)

	var owner string
	if err := db.Raw(`SELECT u.username FROM tenant_members tm JOIN users u ON u.user_id = tm.user_id
		WHERE tm.` + rootOwner + ` AND tm.deleted_at IS NULL`).Scan(&owner).Error; err != nil {
		t.Fatal(err)
	}
	if owner != "root-owner" {
		t.Fatalf("root owner changed: %q", owner)
	}
}
