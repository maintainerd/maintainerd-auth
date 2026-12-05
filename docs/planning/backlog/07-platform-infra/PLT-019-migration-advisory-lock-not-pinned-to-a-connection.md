# PLT-019: Migration advisory lock is taken and released on arbitrary pooled connections, and is incompatible with the PgBouncer transaction pooling the runbook recommends

| Field | Value |
|---|---|
| Status | ✅ Done |
| Type | Bug |
| Severity | Low |
| Confidence | Confirmed (re-audit 2026-11-28) — lock and unlock both go through the pool via `sqlDB.ExecContext`, never a pinned `*sql.Conn` (`internal/platform/runner/migration.go:137-140`); migrations then run on other pooled connections (`:155-158`). The runtime loss of the lock under pool churn / PgBouncer is the consequence, not separately reproduced. |
| Mode | Both |
| Component | `internal/platform/runner/migration.go`, `internal/platform/config/db.go`, `docs/operations/operator-runbook.md` |
| Standard | CWE-667 (Improper Locking) |

## Summary
`RunMigrations` acquires a **session-level** `pg_advisory_lock` with `sqlDB.ExecContext`. That borrows an arbitrary connection from the pool and returns it immediately. Migrations run on whatever connections gorm picks, and the deferred `pg_advisory_unlock` again runs on an arbitrary connection. It works today only because startup is single-goroutine and the pool usually hands back the same idle connection. If the locking connection is recycled (`ConnMaxIdleTime` 90 s, `ConnMaxLifetime` 300 s) during a long migration, the lock is released mid-run. If unlock lands on a different session, it returns `false` (unchecked) and the lock leaks until that connection closes. Behind PgBouncer in transaction mode (recommended in the runbook), session locks attach to random server connections. The DSN's `options='-c statement_timeout=…'` startup parameter is also rejected by PgBouncer unless it is listed in `ignore_startup_parameters`.

## Evidence
`internal/platform/runner/migration.go:137-140`:
```go
if _, err := sqlDB.ExecContext(ctx, "SELECT pg_advisory_lock($1)", advisoryLockKey); err != nil {
    return fmt.Errorf("migration: acquire advisory lock: %w", err)
}
defer sqlDB.ExecContext(ctx, "SELECT pg_advisory_unlock($1)", advisoryLockKey) //nolint:errcheck
```
`migration.go:155-158`: `m.Fn(db)` and `recordMigration(db, …)` run through gorm's pool. They are separate statements, not one transaction, so a crash between them re-runs the migration.
`internal/platform/config/db.go:41-44` (pool idle/lifetime) and `:71-74` (DSN `options='-c statement_timeout=%d'`).
`docs/operations/operator-runbook.md:122-136`: "front Postgres with PgBouncer in transaction mode" and `:225` "guarded by a Postgres advisory lock … so concurrent replicas are safe".

## Impact / failure scenario
- A long migration (post-release `CREATE INDEX CONCURRENTLY` on large tables, as `database-migrations.md` requires) outlives the connection lifetime. The lock is dropped and a second replica starts applying the same migrations concurrently.
- With PgBouncer: connections fail at startup (`unsupported startup parameter: options`), or the lock leaks and the next deploy's `pg_advisory_lock` blocks until `statement_timeout` cancels it, failing startup.

## Root cause
A session-scoped lock used through a connection pool without pinning a connection.

## Recommended fix
- Pin a connection with `conn, _ := sqlDB.Conn(ctx)`, run lock, migrations (via `gorm.Open` on that conn or `db.Session(&gorm.Session{…})` bound to it) and unlock on it, then `conn.Close()`. Check the unlock result.
- Or wrap each migration plus `recordMigration` in one transaction and take `pg_advisory_xact_lock` at its start (PgBouncer-safe). Use a separate non-transactional path for `CONCURRENTLY` migrations.
- Document the PgBouncer requirements (`ignore_startup_parameters = options` or set `statement_timeout` per role; pgx simple protocol or `max_prepared_statements`), or recommend session pooling for the migration step.

## Acceptance criteria
- [ ] Lock, all migration statements and unlock provably use one session (test with `pg_stat_activity`/`pg_locks`).
- [ ] Unlock failure is logged and returned.
- [ ] The runbook's PgBouncer section lists the required settings, or advises running migrations directly against Postgres.

## Tests to add
- Integration test (tag `integration`): start two `RunMigrations` concurrently with `SetMaxIdleConns(0)` to force connection churn, and assert serialisation (no duplicate-object errors, one record per version).

## Related
- PLT-020 (DB connection settings), 04-tenancy-clients-setup (multi-replica bootstrap).

## Re-audit 2026-11-28
Re-read `internal/platform/runner/migration.go:119-160`: unchanged. `pg_advisory_lock` / deferred `pg_advisory_unlock` are issued with `sqlDB.ExecContext` on whatever pooled connection is free, and the unlock result is discarded (`//nolint:errcheck`). The mechanism in this ticket is therefore confirmed from code. The fix direction stands and keeps the existing behaviour (one fixed lock key, migrations serialised across replicas): take `conn, _ := sqlDB.Conn(ctx)`, lock/unlock on `conn`, run the migration loop while holding it, check the unlock result.

## Fix 2026-11-28
- `RunMigrations` pins one `*sql.Conn` (`sqlDB.Conn(ctx)`), takes `pg_advisory_lock` on it, runs every migration and `schema_migrations` read/write through a gorm session whose `Statement.ConnPool` is that connection, and unlocks on it. The unlock result is scanned: an error or `false` (lock not held by this session) is logged and returned (joined with any migration error). Same lock key and serialisation as before.
- Runbook PgBouncer section lists the requirements: migrate against Postgres directly or via a session-mode pool, and `ignore_startup_parameters = options` with `statement_timeout` set on the role.
- Tests: `TestRunMigrations_PinsOneConnection` (migration sees a `*sql.Conn`; unlock returning false is an error), both failed before. Existing runner tests now expect the unlock as a query.
- Not done: the integration test with real Postgres and connection churn; per-migration transaction.
