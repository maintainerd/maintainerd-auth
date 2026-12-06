# ARC-014: Background workers have four lifecycle styles, and some are started during wiring with `context.Background()`

| Field | Value |
|---|---|
| Status | 🟨 Partial (checklist rows 1–11 done; row 12 belongs to ARC-018; `auditlog.StartHistoryRetentionRunner` still takes *gorm.DB and is not a checklist row; the errgroup and `worker_<name>.go` naming in the target pattern are not done) |
| Type | Architecture · Consistency |
| Severity | Medium |
| Confidence | Confirmed |
| Component | `cmd/server/workers.go`, `internal/app/services.go`, `internal/{authevent,tenant,oauth,user,event}`, `internal/platform/runner` |

## Summary
`code-structure.md` says background workers live in `cmd/server/workers.go` and "share the bootstrap cancellation context". Some do. Others are started in four other ways:
1. `go startX(ctx, db, …)` from `workers.go` (the target).
2. A `Start*` function that spawns its own goroutine and is called without `go` (`authevent.StartPartitionManager`).
3. An object with `Start()`/`Stop()` and no ctx, started **inside dependency wiring** (`event.RetentionRunner`, relay, retrier).
4. A sweeper started inside `initServices` with `context.Background()`, so shutdown can never stop it (`oauth.SweepExpiredBrokerSessions`).

Workers also take `*gorm.DB` and build their own repositories, including other domains' (`oauth.StartCleanupRunner`). File naming has 8 variants (`*_runner.go`, `retention.go`, `service_retention.go`, `partition.go`, `sweeper.go`, `service_data_erasure.go`, `key_rotation.go`, the secret-refresh runner). This is the structural side of PLT-021 (shutdown does not drain workers).

## Evidence
Wiring-time goroutines that are never cancelled (`internal/app/services.go:195-196,414`):
```go
	retentionRunner := event.NewRetentionRunner(r.outboxRepo, r.deliveryHistoryRepo)
	retentionRunner.Start()
	…
	oauth.SweepExpiredBrokerSessions(context.Background(), db, 5*time.Minute)
```
The target shape (`cmd/server/workers.go:31-38`):
```go
func startBackgroundWorkers(ctx context.Context, application *app.App, serverApplication *appserver.Application) {
	go startRetentionRunner(ctx, application.AuthEventService, application.DB, …)
	go startTenantRetentionRunner(ctx, application.DB, …)
	go startCleanupRunner(ctx, application.DB, 5*time.Minute)
```
A self-spawning start called without `go` from the same function (`cmd/server/workers.go:46`, `internal/authevent/partition.go:41-42`).

## Target pattern
TARGET-ARCHITECTURE R19.
- Every worker is a type in `worker_<name>.go` with `Run(ctx context.Context) error`, built in `app` from **services**, not `*gorm.DB`.
- `cmd/server/workers.go` starts all of them under one `errgroup` bound to the bootstrap ctx and waits for them on shutdown.
- Nothing starts goroutines during wiring.

## Checklist
| # | Worker (file) | Current style | Status |
|---|---|---|---|
| 1 | `authevent.StartRetentionRunner` (`internal/authevent/service_retention.go:33`) | `go` from workers.go with ctx; takes service **and** db | ✅ Done |
| 2 | `authevent.StartPartitionManager` (`internal/authevent/partition.go:41`) | self-spawning; db-based | ✅ Done |
| 3 | `tenant.StartRetentionRunner` (`internal/tenant/retention.go:16`) | `go` with ctx; raw db transaction | ✅ Done |
| 4 | `oauth.StartCleanupRunner` (`internal/oauth/cleanup_runner.go:17`) | `go` with ctx; builds 18 repositories itself, 8 of them owned by 5 other domains | ✅ Done |
| 5 | `oauth.StartSigningKeyRotationRunner` (`internal/oauth/signing_key_rotation_runner.go:36`) | `go` with ctx; db-based | ✅ Done |
| 6 | `oauth.SweepExpiredBrokerSessions` (`internal/oauth/sweeper.go:15`) | started in `internal/app/services.go:414` with `context.Background()` | ✅ Done |
| 7 | `user.StartDataErasureWorker` (`internal/user/service_data_erasure.go:154`) | worker inside a service file; ctx ✅, takes service ✅ | ✅ Done |
| 8 | `event.RetentionRunner` (`internal/event/retention_runner.go:48`) | `Start()` without ctx, called at `internal/app/services.go:196` | ✅ Done |
| 9 | `event.Relay` / `event.BackgroundRetrier` (`internal/event/relay.go:47`, `retrier.go:60`) | goroutine in constructor/`Start`, stop channel | ✅ Done |
| 10 | `event.WriteGate` (`internal/event/write_gate.go:67,70`), `event` AMQP (`amqp.go:107`) | goroutines in constructors | ✅ Done |
| 11 | `platform/runner` key-rotation and secret-refresh runners | `go` with ctx from workers.go | ✅ Done |
| 12 | `internal/platform/dpop/nonce.go:38` (in-memory GC loop) | dead code (ARC-018) | ⬜ Todo |

## How to enforce going forward
- `forbidigo`: `go ` statements inside `internal/app/**` and inside functions named `New*`.
- An arch test that every exported `Start*`/`Run*` in domain packages has `ctx context.Context` as its first parameter and spawns no goroutine.
- Shutdown test: cancel the bootstrap ctx and assert all workers return within N seconds (pairs with PLT-021).

## Related
PLT-021 (shutdown does not drain gRPC/workers), PLT-015 (retrier claims), PLT-009, ARC-008, ARC-011

## Re-audit 2026-11-28 (HYG)
Still valid. Item 6 is not only a lifecycle problem but a duplicate: `oauth.StartCleanupRunner` already deletes expired broker sessions on the same 5-minute interval (`internal/oauth/cleanup_runner.go:25,91-92`, started from `cmd/server/workers.go:38` with the bootstrap ctx). So `internal/oauth/sweeper.go` and the call at `internal/app/services.go:412-414` can simply be deleted; no behaviour is lost.

Checklist rows: 2 → 🟨 Partial (blocking loop started from workers.go; initial ensure runs there before serving; still db-based). 4 → 🟨 Partial (blocks instead of self-spawning; foreign repos are ARC-004). 6 → ✅ Done (deleted). 8, 9, 10 → ✅ Done. 12 → see ARC-018.

## Fix 2026-12-04
- Row 7 done: `user.StartDataErasureWorker` moved out of the service file into `worker_data_erasure.go`.
- Row 1 (part): `authevent/service_retention.go` (worker only) renamed `worker_retention.go` (+ test); still takes `*gorm.DB` for partition drops.
- Row 12: already gone before this batch (`platform/dpop/nonce.go` no longer exists).
- Open: rows 1–5 take `*gorm.DB` (tenant/auditlog retention, partition manager, oauth cleanup with foreign repositories, signing-key sync); moving them to services needs owner-service purge methods (ARC-004).

**Tests:** `TestDomainWorkersBlockOnTheirContext` in `tests/arch/workers_test.go`: every domain `Start*` function and `Run` method takes ctx first and spawns no goroutine (one listed exception: `event.WriteGate.Run`'s Redis listener, joined before Run returns). R19 allow-list lost `internal/app/webhook_delivery.go:deliverToWebhooks` (ARC-011). Ran `./internal/{authevent,user}`, `./cmd/server`, `./tests/arch`.

**DB:** none

## Fix 2026-12-06
Rows 1–5: no domain worker takes a `*gorm.DB` now. Each takes a narrow port, and `internal/app` builds the port from the pool or a service. `cmd/server/workers.go` passes those ports instead of `application.DB`. The one exception is the audit-history runner, which is not a checklist row. Intervals, the work per tick, the log lines and the shutdown order are unchanged.
- Row 1: `authevent.StartRetentionRunner(ctx, RetentionDeleter, PartitionDropper, …)`. The tenant-retention query and the partition drops moved onto `authevent.PartitionStore` (`partition.go`).
- Row 2: `authevent.StartPartitionManager(ctx, PartitionEnsurer, …)`. The first ensure before serving now calls `application.AuthEventPartitions.EnsurePartitions`.
- Row 3: `tenant.StartRetentionRunner(ctx, RetentionPurger, …)`. The SQL moved into `tenant.RetentionStore` (`ExpiredTenantIDs`, `PurgeTenant` with its own transaction and GUCs, `PruneSlugHistory`). Each tenant is still purged in its own transaction.
- Row 4: `oauth.StartCleanupRunner(ctx, CleanupLock, interval, purges)` builds no repository. `internal/app/expired_row_purges.go` now hands it oauth's purges (`oauth.ExpiredRowPurges`) followed by the other domains', in the same order as before. `oauth.NewCleanupLock(db)` keeps the advisory-lock key private to oauth.
- Row 5: `oauth.StartSigningKeySync(ctx, SigningKeySyncer, …)` gets `KeyRotationService`, which gains `SyncKeys(ctx)`.
- Rows 6, 8, 9, 10: already done by the 2026-11-28 re-audit; the table was not updated then. Row 7 was done on 2026-12-04.
- Still open: `auditlog.StartHistoryRetentionRunner` takes `*gorm.DB`, but it is not a checklist row. The target pattern's single errgroup and the `worker_<name>.go` file names are not done; `workers.go` uses a WaitGroup with a bounded drain.

**Tests:**
- `TestStartPartitionManager_EnsuresEveryTick`, `TestStartRetentionRunner_DropsPartitionsThroughItsPort`, `TestPartitionStore_NilDBIsANoop` (authevent).
- `TestStartCleanupRunner_RunsPurgesUnderTheLock`, `TestNewCleanupLock_FailsWithoutAPool`, `TestStartSigningKeySync_SyncsEveryTickUntilCancelled`, `TestStartSigningKeySync_ReturnsWithoutAKeyService`, `TestKeyRotationService_SyncKeysReadsTheSharedRows` (oauth).
- Every new worker test cancels ctx and checks that the worker returns.
- `TestExpiredRowPurges_CoverTheOtherDomainsTables` now also pins oauth's 10 tables first.
- `TestTenantRetention_PurgesTenantWithHistory_RealDB` passed against a local Postgres 16.

**DB:** none
