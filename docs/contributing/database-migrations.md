# Database Migrations

## Policy: create-only until the v0.2.0 tag, forward-only after it

**Until the `v0.2.0` tag**, migrations are **create-only**: there is no
persistent or production database whose data we must preserve, so we keep the
schema as a set of **canonical create migrations — one `CREATE TABLE` migration
per table — and nothing else.** (v0.1.0 was tagged on 2026-08-14 under this
policy, and its migrations have been edited in place since; that is why
v0.1.0 → v0.2.0 needs a fresh database — see the
[operator runbook](../operations/operator-runbook.md#upgrading-from-v010-to-v020).)

**Do not** add migrations that mutate an existing table:

- ❌ no `ALTER TABLE … ADD COLUMN` / `DROP COLUMN` / `ALTER COLUMN`
- ❌ no `*_add_*`, `*_alter_*`, `*_drop_*`, `*_rename_*`, `*_backfill_*` migration files
- ❌ no data `UPDATE` / backfill migrations

**Instead:** to change a table's schema, **edit that table's original
`NNN_create_<table>_table.go` migration in place** (and update the matching GORM model in
the owning domain package, such as `internal/user`, `internal/client`, or `internal/mfa`).
The schema stays readable as a single source of truth per table, with no archaeology across
a chain of alters.

The only thing that gets a **new** migration is a brand-new table (or a new schema object such
as a rule/index that logically belongs to a table — prefer folding those into that table's
create migration too). New create migrations are appended at the bottom of the registry.

### From the v0.2.0 tag: frozen and forward-only

**Create-only editing ends at the `v0.2.0` tag.** From then on every migration
in the registry is frozen: never edit, reorder, renumber or delete one. A
schema change ships as a **new** migration appended to the registry (`ALTER
TABLE …`, backfills and all), and the person who tags v0.2.0 updates this page
to drop the create-only section above.

The checksum guard (below) enforces this: a deployed database whose applied
SQL differs from the code refuses to start.

### From the v0.2.0 tag: expand/contract

In ecosystem mode auth is on every request path, so an upgrade must not take
it down ([ADR-0006 §3](../adr/0006-standalone-and-ecosystem-modes.md)). During
a rolling update the previous release keeps serving while the new one starts,
and a rollback runs the previous release again on the newer schema. So from
v0.2.0 every schema change is **expand/contract** (a parallel change):

1. **Release N expands.** It only adds: new tables, nullable or defaulted
   columns, new indexes (`CONCURRENTLY` on the large tables, see below), new
   constraints added `NOT VALID` and validated in a later migration, and
   idempotent backfills. It never drops, renames or narrows anything that
   release N-1 reads or writes.
2. **Release N-1 must run on schema N.** Its code keeps working after N's
   migrations, because they only added things it does not know about. A
   replica with `MIGRATE_ON_BOOT=false` therefore starts on a database that
   has migrations its build does not know (it logs them); it still refuses a
   checksum mismatch, and it refuses to start while its own migrations are not
   applied (`auth migrate` first).
3. **Release N+1 (or later) contracts.** It may drop or tighten only what
   release N already stopped using. A rename is three steps: N adds the new
   column, writes both and backfills; N+1 reads the new one; N+2 drops the old
   one.
4. **A migration never needs the code of its own release.** It runs before
   the rollout (`auth migrate`), while release N-1 serves.

The release preflight runs release N-1's binary on schema N (step K3b in
[`release-preflight.md`](../operations/release-preflight.md)). Its CI job
starts with the first release after v0.2.0: that is the first pair of releases
that both carry frozen, checksummed migrations (PLT-037).

### Running migrations

- **Standalone (default).** `MIGRATE_ON_BOOT=true`: the server applies pending
  migrations when it starts, under the advisory lock, so one container is all
  an operator runs.
- **Ecosystem and any rolling deployment.** Run `auth migrate` once as a
  pre-upgrade job (a Kubernetes Job or Helm pre-upgrade hook), with the same
  environment and secrets as the server, then roll the replicas with
  `MIGRATE_ON_BOOT=false`. `auth migrate` applies pending migrations under the
  advisory lock and exits non-zero on any failure, so the rollout does not
  start. Replicas then only read `schema_migrations`: they take no lock and
  never wait for one another.

---

## How migrations work

- The ordered registry lives in
  [`internal/platform/runner/migration.go`](../../internal/platform/runner/migration.go) —
  a slice of `{Version, Fn}` entries applied in order.
- Each migration lives in `internal/platform/database/migration/NNN_create_<table>_table.go`
  as a `migration.Migration` value: the SQL statements it executes, in order. The runner
  executes exactly those strings; there is no Go logic in a migration.
- Applied versions are tracked in a `schema_migrations` table; a migration runs once and is
  then skipped on subsequent boots. A PostgreSQL advisory lock serialises concurrent starts
  and `auth migrate` runs; the tracking table itself is created under that lock, because
  concurrent `CREATE TABLE IF NOT EXISTS` is not safe in Postgres.
- Each row also stores the migration's **checksum**: the SHA-256 of its statements
  (`Migration.Checksum`). Any change to the SQL text, whitespace and comments included,
  changes it.
- On every boot, under the advisory lock and before applying anything, the runner checks
  every row against the code and refuses to start when a checksum differs, a checksum is
  missing (a v0.1.0-era database) or a version is unknown to the build.
  `MIGRATIONS_VALIDATE=warn` downgrades that to error logs; it is dangerous and only for
  incident triage (see [environment variables](environment-variables.md)).

### Local workflow when you edit a create migration

Because applied versions are recorded in `schema_migrations`, **editing a migration that your
local DB has already applied will NOT re-run it** — and the next boot refuses to start with
"migration NNN_… was applied with different SQL". Reset your local database so the edited SQL
is applied to a fresh schema:

```bash
# drop & recreate the dev database (e.g. via docker compose volume reset), then:
go run ./cmd/server   # migrations re-run from scratch against the empty DB
```

CI always starts from an empty database, so it always reflects the edited migrations.

---

## Checklist when changing the schema (until v0.2.0)

1. Edit the table's `NNN_create_<table>_table.go` SQL (add/remove/modify the column there).
2. Update the matching GORM model struct in the owning package.
3. Update any affected seeders, repositories, and tests.
4. Reset your local DB and run the app to confirm the schema applies cleanly from empty.
5. Do **not** create a new `*_add_*` / `*_alter_*` migration.

## Post-release index creation

From the v0.2.0 freeze (see above), all new index DDL on the
following high-volume tables **must** use `CREATE INDEX CONCURRENTLY` (outside a
transaction, in its own migration):

- `users`
- `auth_events`
- `oauth_refresh_tokens`
- `user_identities`

`CONCURRENTLY` avoids locking the table for writes during index builds. Put
`CREATE INDEX CONCURRENTLY IF NOT EXISTS` in its own element of the
`migration.Migration` slice: the runner executes each element separately, and
Postgres runs a multi-statement string in one implicit transaction, which
`CONCURRENTLY` refuses.

Regular (non-CONCURRENTLY) index DDL remains acceptable for all other tables.
