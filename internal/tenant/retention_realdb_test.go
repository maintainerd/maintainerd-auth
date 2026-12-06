package tenant_test

import (
	"context"
	"os"
	"testing"
	"time"

	"github.com/maintainerd/maintainerd-auth/internal/platform/config"
	"github.com/maintainerd/maintainerd-auth/internal/platform/runner"
	"github.com/maintainerd/maintainerd-auth/internal/tenant"
	"gorm.io/driver/postgres"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"
)

// TestTenantRetention_PurgesTenantWithHistory runs the real purge against an
// empty scratch database (opt-in, like the runner's MIGCHECK tests). sqlmock
// never fires the append-only triggers, which is how a tenant with policy
// history, token exchanges or audited users became impossible to purge (DAT-006).
//
//	MIGCHECK_DSN="host=... dbname=<throwaway>" go test ./internal/tenant/ -run RealDB
func TestTenantRetention_PurgesTenantWithHistory_RealDB(t *testing.T) {
	dsn := os.Getenv("MIGCHECK_DSN")
	if dsn == "" {
		t.Skip("MIGCHECK_DSN not set")
	}
	db, err := gorm.Open(postgres.Open(dsn), &gorm.Config{Logger: logger.Default.LogMode(logger.Silent)})
	if err != nil {
		t.Fatal(err)
	}
	var current string
	if err := db.Raw("SELECT current_database()").Scan(&current).Error; err != nil || current == "" || current == "maintainerd" {
		t.Fatalf("refusing to reset database %q (%v)", current, err)
	}
	for _, q := range []string{"DROP SCHEMA public CASCADE", "CREATE SCHEMA public"} {
		if err := db.Exec(q).Error; err != nil {
			t.Fatal(err)
		}
	}
	if err := runner.RunMigrations(db, config.MigrationsValidateStrict); err != nil {
		t.Fatal(err)
	}

	id := func(sql string, args ...any) int64 {
		t.Helper()
		var v int64
		if err := db.Raw(sql, args...).Scan(&v).Error; err != nil {
			t.Fatalf("%s: %v", sql, err)
		}
		return v
	}
	seed := func(name string, deletedDaysAgo int) int64 {
		tid := id(`INSERT INTO tenants (tenant_uuid, name, deleted_at)
			VALUES (gen_random_uuid(), ?, CASE WHEN ? > 0 THEN now() - make_interval(days => ?) END) RETURNING tenant_id`, name, deletedDaysAgo, deletedDaysAgo)
		uid := id(`INSERT INTO users (user_uuid, tenant_id, username) VALUES (gen_random_uuid(), ?, 'u') RETURNING user_id`, tid)
		cid := id(`INSERT INTO clients (client_uuid, tenant_id, name, display_name, client_type) VALUES (gen_random_uuid(), ?, 'c', 'c', 'spa') RETURNING client_id`, tid)
		pid := id(`INSERT INTO policies (policy_uuid, tenant_id, name, version, document) VALUES (gen_random_uuid(), ?, 'p', '1', '{"statement":[]}') RETURNING policy_id`, tid)
		id(`INSERT INTO policy_version_history (tenant_id, policy_id, version_number, name, policy_version) VALUES (?, ?, 1, 'p', '1') RETURNING policy_id`, tid, pid)
		id(`INSERT INTO oauth_token_exchanges (tenant_id, actor_client_id, subject_user_id, subject_token_type, requested_token_type, exchange_type)
			VALUES (?, ?, ?, 'urn:ietf:params:oauth:token-type:jwt', 'urn:ietf:params:oauth:token-type:access_token', 'delegation') RETURNING tenant_id`, tid, cid, uid)
		id(`INSERT INTO auth_events (tenant_id, actor_user_id, target_user_id, ip_address, category, event_type, result)
			VALUES (?, ?, ?, '127.0.0.1', 'AUTHN', 'login', 'success') RETURNING tenant_id`, tid, uid, uid)
		id(`INSERT INTO management_audit_log (tenant_id, actor_user_id, action, resource_type, resource_id)
			VALUES (?, ?, 'update', 'policy', 'p') RETURNING tenant_id`, tid, uid)
		return tid
	}
	a, b, live := seed("expired-a", 40), seed("expired-b", 40), seed("live", 0)

	tenant.RunTenantRetention(context.Background(), tenant.NewRetentionStore(db), 30*24*time.Hour)

	if n := id(`SELECT count(*) FROM tenants WHERE tenant_id IN (?, ?)`, a, b); n != 0 {
		t.Fatalf("%d expired tenants survived the purge", n)
	}
	if n := id(`SELECT count(*) FROM tenants WHERE tenant_id = ?`, live); n != 1 {
		t.Fatal("a live tenant was purged")
	}
	// The exemption is purge-only: outside it the history stays append-only.
	for _, q := range []string{
		`DELETE FROM policy_version_history WHERE tenant_id = ?`,
		`DELETE FROM oauth_token_exchanges WHERE tenant_id = ?`,
		`UPDATE auth_events SET actor_user_id = NULL WHERE tenant_id = ?`,
		`UPDATE management_audit_log SET actor_user_id = NULL WHERE tenant_id = ?`,
	} {
		if err := db.Exec(q, live).Error; err == nil {
			t.Errorf("%s succeeded without the purge flag", q)
		}
	}
}
