package auditlog_test

import (
	"context"
	"os"
	"testing"
	"time"

	"github.com/maintainerd/maintainerd-auth/internal/auditlog"
	"github.com/maintainerd/maintainerd-auth/internal/platform/config"
	"github.com/maintainerd/maintainerd-auth/internal/platform/runner"
	"gorm.io/driver/postgres"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"
)

// TestPurgeExpiredHistory_RealDB runs history retention against an empty
// scratch database (opt-in, like the runner's MIGCHECK tests). sqlmock never
// fires the append-only triggers, which is where the retention exemption lives.
//
//	MIGCHECK_DSN="host=... dbname=<throwaway>" go test ./internal/auditlog/ -run RealDB
func TestPurgeExpiredHistory_RealDB(t *testing.T) {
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
	// seed writes one row per history table, ageDays old.
	seed := func(tid, cid, pid, sid int64, ageDays int) {
		at := time.Now().Add(-time.Duration(ageDays) * 24 * time.Hour)
		id(`INSERT INTO management_audit_log (tenant_id, action, resource_type, resource_id, created_at)
			VALUES (?, 'update', 'policy', 'p', ?) RETURNING tenant_id`, tid, at)
		id(`INSERT INTO security_settings_audit (security_settings_audit_uuid, tenant_id, security_setting_id, change_type, created_at)
			VALUES (gen_random_uuid(), ?, ?, 'update_mfa_config', ?) RETURNING tenant_id`, tid, sid, at)
		id(`INSERT INTO oauth_token_exchanges (tenant_id, actor_client_id, subject_token_type, requested_token_type, exchange_type, created_at)
			VALUES (?, ?, 'urn:ietf:params:oauth:token-type:jwt', 'urn:ietf:params:oauth:token-type:access_token', 'delegation', ?) RETURNING tenant_id`, tid, cid, at)
		id(`INSERT INTO policy_version_history (tenant_id, policy_id, version_number, name, policy_version, snapshot_at)
			VALUES (?, ?, (SELECT COALESCE(MAX(version_number), 0) + 1 FROM policy_version_history WHERE policy_id = ?), 'p', '1', ?) RETURNING tenant_id`, tid, pid, pid, at)
	}
	tenant := func(name string, retentionDays int) int64 {
		tid := id(`INSERT INTO tenants (tenant_uuid, name) VALUES (gen_random_uuid(), ?) RETURNING tenant_id`, name)
		if retentionDays > 0 {
			id(`INSERT INTO tenant_settings (tenant_setting_uuid, tenant_id, audit_config)
				VALUES (gen_random_uuid(), ?, jsonb_build_object('retention_days', ?::int)) RETURNING tenant_id`, tid, retentionDays)
		}
		cid := id(`INSERT INTO clients (client_uuid, tenant_id, name, display_name, client_type) VALUES (gen_random_uuid(), ?, 'c', 'c', 'spa') RETURNING client_id`, tid)
		pid := id(`INSERT INTO policies (policy_uuid, tenant_id, name, version, document) VALUES (gen_random_uuid(), ?, 'p', '1', '{"statement":[]}') RETURNING policy_id`, tid)
		sid := id(`INSERT INTO security_settings (security_setting_uuid, tenant_id) VALUES (gen_random_uuid(), ?) RETURNING security_setting_id`, tid)
		seed(tid, cid, pid, sid, 60)
		seed(tid, cid, pid, sid, 1)
		return tid
	}
	short := tenant("short", 30)   // 60-day-old rows expire
	defaulted := tenant("dflt", 0) // no settings: 365-day default keeps both

	n, err := auditlog.PurgeExpiredHistory(context.Background(), db, time.Now(), auditlog.DefaultHistoryRetentionDays)
	if err != nil {
		t.Fatal(err)
	}
	if n != 4 {
		t.Fatalf("deleted %d rows, want 4 (one per table for the 30-day tenant)", n)
	}
	for _, table := range []string{"management_audit_log", "security_settings_audit", "oauth_token_exchanges", "policy_version_history"} {
		if got := id(`SELECT count(*) FROM `+table+` WHERE tenant_id = ?`, short); got != 1 {
			t.Errorf("%s: short-retention tenant has %d rows, want 1", table, got)
		}
		if got := id(`SELECT count(*) FROM `+table+` WHERE tenant_id = ?`, defaulted); got != 2 {
			t.Errorf("%s: default-retention tenant has %d rows, want 2", table, got)
		}
	}
	// The exemption is DELETE-only: retention can never rewrite history.
	err = db.Transaction(func(tx *gorm.DB) error {
		if err := tx.Exec("SELECT set_config('maintainerd.allow_oauth_token_exchange_delete', 'retention', true)").Error; err != nil {
			return err
		}
		return tx.Exec(`UPDATE oauth_token_exchanges SET exchange_type = 'x'`).Error
	})
	if err == nil {
		t.Fatal("an UPDATE under the retention exemption was allowed")
	}
}
