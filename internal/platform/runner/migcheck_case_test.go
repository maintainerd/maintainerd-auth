package runner_test

import "testing"

// TestUserIdentifiersUniqueIgnoringCase: Alice@x.io and alice@x.io (and the same
// for usernames) are one account in a tenant, enforced by the index (PLT-016).
func TestUserIdentifiersUniqueIgnoringCase(t *testing.T) {
	db := freshMigratedDB(t)
	var tid int64
	if err := db.Raw(`INSERT INTO tenants (tenant_uuid, name) VALUES (gen_random_uuid(), 't') RETURNING tenant_id`).Scan(&tid).Error; err != nil {
		t.Fatal(err)
	}
	if err := db.Exec(`INSERT INTO users (user_uuid, tenant_id, username, email) VALUES (gen_random_uuid(), ?, 'Alice', 'Alice@Example.com')`, tid).Error; err != nil {
		t.Fatal(err)
	}
	if err := db.Exec(`INSERT INTO users (user_uuid, tenant_id, username, email) VALUES (gen_random_uuid(), ?, 'other', 'alice@example.com')`, tid).Error; err == nil {
		t.Error("a case variant of an existing email was accepted")
	}
	if err := db.Exec(`INSERT INTO users (user_uuid, tenant_id, username, email) VALUES (gen_random_uuid(), ?, 'ALICE', 'b@example.com')`, tid).Error; err == nil {
		t.Error("a case variant of an existing username was accepted")
	}
	var n int64
	if err := db.Raw(`SELECT count(*) FROM users WHERE lower(email) = lower(?) AND tenant_id = ?`, "ALICE@example.COM", tid).Scan(&n).Error; err != nil || n != 1 {
		t.Errorf("case-insensitive lookup found %d rows (%v), want 1", n, err)
	}
}
