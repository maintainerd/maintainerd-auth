# PLT-037: There is no zero-downtime upgrade path: migrations run at boot on every replica, there is no migrate command, and no expand/contract rule exists for after v0.2.0

| Field | Value |
|---|---|
| Status | 🟨 Partial (the CI job running release N-1 on schema N waits for the first release after v0.2.0) |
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

## Fix 2026-12-07
- `auth migrate` (`cmd/server/migrate.go`, `runMigrate`): loads the server's configuration, applies pending migrations under the advisory lock and exits; non-zero on any failure. `main.go` dispatches `healthcheck` and `migrate` from one `subcommands` map.
- `MIGRATE_ON_BOOT` (`config.MigrateOnBoot`, default `true`, a non-boolean fails startup). `prepareSchema` migrates at boot when true. When false, boot calls the new `runner.CheckMigrations`: it reads `schema_migrations` only (no bootstrap, no lock), refuses to start while this build has unapplied migrations or an applied checksum differs, and logs without refusing a migration the build does not know, so release N-1 starts on schema N. `MIGRATIONS_VALIDATE=warn` still downgrades the refusals to logs. Standalone behaviour is unchanged.
- Lock: `RunMigrations` now creates `schema_migrations` under the advisory lock; before, two sessions could run `CREATE TABLE IF NOT EXISTS` at once, which Postgres does not make safe. `TestConcurrentBootsMigrateOnce` (opt-in real DB, `MIGCHECK_DSN`) runs four migrators against an empty database at once and checks every migration is recorded once and `CheckMigrations` then passes. The race did not reproduce in five local runs with the old order, so the test guards the new order rather than proving the old bug.
- Policy: `docs/contributing/database-migrations.md` keeps the create-only rule until v0.2.0 and adds "From the v0.2.0 tag: expand/contract" (N expands, N-1 runs on schema N, N+1 contracts, the three-step rename) and "Running migrations" (standalone default vs `auth migrate` + `MIGRATE_ON_BOOT=false`). `release-preflight.md` gains step K3b (release N-1 on schema N); the runbook's upgrade and rollback steps and the env reference are updated.
- Tests: `TestCheckMigrations` (runner, sqlmock: current, newer, pending, drifted, warn, missing table), `TestRunMigrations_Errors` (lock before bootstrap), `TestRunMigrate`, `TestPrepareSchema`, `TestWrapErr`, `TestSubcommands` (cmd/server), the `MIGRATE_ON_BOOT and SIGNING_KEY_ROTATION_DAYS` case of `TestInit` (config).
- Left: the N-1 compatibility CI job. Before v0.2.0 there is no previous release with frozen, checksummed migrations to run, so it starts with the first release after v0.2.0 (K3b is the manual step until then).
