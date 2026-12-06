# PLT-035: Retention and partition jobs run on every replica without a lock, so horizontal scaling multiplies concurrent deletes and DDL

| Field | Value |
|---|---|
| Status | ⬜ Todo |
| Type | Bug |
| Severity | Medium |
| Confidence | Confirmed (traced in code) |
| Mode | Both |
| Component | `cmd/server/workers.go`, `internal/authevent/partition.go` |
| Standard | ADR-0006 §3 (stateless horizontal scaling; singleton jobs take a lock) |
| Found | ADR-0006 gap audit 2026-12-06 |

## Summary
Ephemeral-row cleanup takes a Postgres advisory lock so one replica runs it. Auth-event retention, tenant retention, audit-history retention and the partition manager have no lock, so every replica runs them on the same timers. With N replicas the same large `DELETE`s run N times concurrently, and N processes run `CREATE TABLE IF NOT EXISTS … PARTITION OF` together.

## Evidence
- Unlocked: `retention`, `tenantRetention`, `history` (`cmd/server/workers.go:63-70`) and `partitions` (`:84-87`).
- Locked for contrast: `cleanup(ctx, application.CleanupLock, …)` (`workers.go:75`; `internal/oauth/cleanup_runner.go:13-26`; `internal/platform/database/advisory_lock.go:13-36`).

## Impact / failure scenario
Lock contention and duplicate I/O on the largest tables grow with replica count, exactly when the platform scales auth out.

## Root cause
The lock was added for cleanup only.

## Recommended fix
Run each of the four jobs through the same `RunExclusive` advisory-lock helper, each with its own lock key.

## Acceptance criteria
- [ ] With two replicas, each job runs once per interval (one replica logs "skipped: lock held").

## Tests to add
- A unit test per runner with a fake lock that is held; an integration test with two runners on one database.

## Related
PLT-015, PLT-023. ADR-0006 §3.
