package runner_test

import (
	"context"
	"sync"
	"testing"

	"github.com/maintainerd/maintainerd-auth/internal/platform/config"
	"github.com/maintainerd/maintainerd-auth/internal/platform/runner"
)

// TestConcurrentBootsMigrateOnce starts several migrators against one empty
// database at the same moment, as replicas with MIGRATE_ON_BOOT=true (or a
// migrate job racing a replica) do (PLT-037). Every one must succeed, each
// migration must be recorded once, and a replica that skips migrating must
// then find the schema current. Opt-in like the other real-DB tests
// (MIGCHECK_DSN).
func TestConcurrentBootsMigrateOnce(t *testing.T) {
	db := emptyScratchDB(t)
	sqlDB, err := db.DB()
	if err != nil {
		t.Fatalf("sql.DB: %v", err)
	}
	// One pinned connection per migrator, plus room for nothing else, so the
	// sessions really contend for the advisory lock.
	const migrators = 4
	sqlDB.SetMaxOpenConns(migrators)

	var wg sync.WaitGroup
	errs := make(chan error, migrators)
	start := make(chan struct{})
	for range migrators {
		wg.Go(func() {
			<-start
			errs <- runner.RunMigrations(db, config.MigrationsValidateStrict)
		})
	}
	close(start)
	wg.Wait()
	close(errs)
	for err := range errs {
		if err != nil {
			t.Fatalf("a concurrent migrator failed: %v", err)
		}
	}

	var dupes int64
	if err := db.Raw("SELECT COUNT(*) FROM (SELECT version FROM schema_migrations GROUP BY version HAVING COUNT(*) > 1) d").Scan(&dupes).Error; err != nil {
		t.Fatalf("count duplicates: %v", err)
	}
	if dupes != 0 {
		t.Fatalf("%d migrations were recorded more than once", dupes)
	}
	if err := runner.CheckMigrations(context.Background(), db, config.MigrationsValidateStrict); err != nil {
		t.Fatalf("CheckMigrations after migrate: %v", err)
	}
}
