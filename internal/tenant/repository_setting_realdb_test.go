package tenant_test

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"sync"
	"testing"

	"github.com/maintainerd/maintainerd-auth/internal/platform/config"
	"github.com/maintainerd/maintainerd-auth/internal/platform/runner"
	"github.com/maintainerd/maintainerd-auth/internal/tenant"
	"gorm.io/driver/postgres"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"
)

// TestTenantSettingMergeConfig_ConcurrentSections_RealDB pins DAT-013: section
// saves merge in one UPDATE, so concurrent saves of different sections (and of
// different keys in one section) all survive. The old read-modify-Save wrote
// the whole row back and lost all but the last writer.
//
//	MIGCHECK_DSN="host=... dbname=<throwaway>" go test ./internal/tenant/ -run RealDB
func TestTenantSettingMergeConfig_ConcurrentSections_RealDB(t *testing.T) {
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
	var tid int64
	if err := db.Raw(`INSERT INTO tenants (tenant_uuid, name) VALUES (gen_random_uuid(), 'merge') RETURNING tenant_id`).Scan(&tid).Error; err != nil {
		t.Fatal(err)
	}
	if err := db.Exec(`INSERT INTO tenant_settings (tenant_setting_uuid, tenant_id, rate_limit_config, audit_config, maintenance_config)
		VALUES (gen_random_uuid(), ?, '{"exempt_ips":["10.0.0.1"]}', '{"event_types":["login"]}', '{}')`, tid).Error; err != nil {
		t.Fatal(err)
	}

	repo := tenant.NewTenantSettingRepository(db)
	var wg sync.WaitGroup
	errs := make(chan error, 40)
	for i := 0; i < 20; i++ {
		key := fmt.Sprintf("k%d", i)
		for _, col := range []string{"audit_config", "rate_limit_config"} {
			wg.Add(1)
			go func(col string) {
				defer wg.Done()
				_, err := repo.MergeConfig(context.Background(), tid, col, []byte(`{"`+key+`":true}`))
				errs <- err
			}(col)
		}
	}
	wg.Wait()
	close(errs)
	for err := range errs {
		if err != nil {
			t.Fatal(err)
		}
	}

	got, err := repo.FindByTenantID(context.Background(), tid)
	if err != nil || got == nil {
		t.Fatalf("find: %v", err)
	}
	var audit, rate map[string]any
	_ = json.Unmarshal(got.AuditConfig, &audit)
	_ = json.Unmarshal(got.RateLimitConfig, &rate)
	if len(audit) != 21 || audit["event_types"] == nil {
		t.Fatalf("audit_config lost keys: %v", audit)
	}
	if len(rate) != 21 || rate["exempt_ips"] == nil {
		t.Fatalf("rate_limit_config lost keys: %v", rate)
	}
	if _, err := repo.MergeConfig(context.Background(), tid, "tenant_id", []byte(`{}`)); err == nil {
		t.Fatal("a non-config column must be refused")
	}
	if s, err := repo.MergeConfig(context.Background(), tid+999, "audit_config", []byte(`{}`)); err != nil || s != nil {
		t.Fatalf("missing tenant: got %v, %v; want nil, nil", s, err)
	}
}
