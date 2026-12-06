# PLT-037: There is no zero-downtime upgrade path: migrations run at boot on every replica, there is no migrate command, and no expand/contract rule exists for after v0.2.0

| Field | Value |
|---|---|
| Status | ⬜ Todo |
| Type | Design change |
| Severity | Medium |
| Confidence | Confirmed (traced in code and docs) |
| Mode | Both |
| Component | `cmd/server/bootstrap.go`, `cmd/server/main.go`, `internal/platform/runner/migration.go`, `docs/contributing/database-migrations.md`, `docs/operations/operator-runbook.md` |
| Standard | ADR-0006 §3; expand/contract (parallel change) migrations |
| Found | ADR-0006 gap audit 2026-12-06 |

## Summary
A system service is upgraded while it serves. Today every replica runs migrations in its boot path, serialised by an advisory lock, so a rolling update makes new pods wait behind each other's lock while old pods still serve the old schema. Nothing says a migration must keep the previous release working. The runbook's advice is "run one instance first", which is a manual step an orchestrator cannot follow.

## Evidence
- Migrations run in `run()` before app wiring (`cmd/server/bootstrap.go:83-87`), under a session advisory lock (`internal/platform/runner/migration.go:146-172`).
- `main.go` handles only the `healthcheck` subcommand (`cmd/server/main.go:12`).
- The post-v0.2.0 policy is "frozen and forward-only" with no compatibility rule (`docs/contributing/database-migrations.md:29-38`); the runbook suggests one instance first (`docs/operations/operator-runbook.md:243`).

## Impact / failure scenario
After v0.2.0 the first migration that renames or drops a column breaks the old replicas still serving during a rollout, which is an outage for the whole platform.

## Root cause
The deployment model so far is one instance with a short restart.

## Recommended fix
- Add `auth migrate` (run migrations, then exit), and `MIGRATE_ON_BOOT` (default `true` for standalone; core sets `false` and runs `auth migrate` as a pre-upgrade job).
- Add to `database-migrations.md`, effective at v0.2.0: every migration is expand/contract. Release N adds columns and tables and backfills; release N+1 may drop what N stopped using. Release N's code must run on schema N-1 and N.
- Add a CI check that runs release N-1's binary against schema N (the release preflight in `docs/operations/release-preflight.md`).

## Acceptance criteria
- [ ] `auth migrate` exists and the server can start with `MIGRATE_ON_BOOT=false`.
- [ ] The migration policy states the expand/contract rule and the N-1 compatibility check runs in CI from v0.2.0.

## Tests to add
- `cmd/server` test for the subcommand; a CI job for N-1 compatibility.

## Related
PLT-019. ADR-0006 §3.
