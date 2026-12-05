# Working on the backlog

The improvement backlog lives in [`docs/planning/backlog/`](../planning/backlog/README.md). It comes from a full audit of security, OAuth/OIDC, multi-tenancy, data, architecture, tests and both frontends. The goal is parity with Keycloak, Auth0 and Cognito, or better. This page tells a contributor, human or agent, how to take a ticket from open to done.

## Where things are

| What | Where |
|---|---|
| Ticket index, by area and status | [`docs/planning/backlog/README.md`](../planning/backlog/README.md) |
| Tickets | `docs/planning/backlog/<NN-area>/<ID>-<slug>.md`, e.g. `10-architecture-consistency/ARC-012-….md` |
| Product decisions already made | [`DECISIONS-2026-12-05.md`](../planning/backlog/DECISIONS-2026-12-05.md) and [`docs/adr/`](../adr/) |
| Code layout rules | [`code-structure.md`](code-structure.md), [`architecture.md`](architecture.md) |
| Test standards | [`testing.md`](testing.md) |
| Migration policy | [`database-migrations.md`](database-migrations.md) |

Each ticket has a header table (Status, Type, Severity, Component, Standard), a summary, the evidence, a recommended fix, acceptance criteria, and one `## Fix <date>` section for every pass made on it. **Read every Fix section before you start.** The status row and the latest Fix section say what is still open.

## How decisions are made

The project owner has delegated product decisions: choose the industry standard (RFCs, OIDC specs, and Keycloak, Auth0 or Cognito behaviour), state the choice briefly, and proceed.

- Prefer configurable defaults over hard-coded limits, unless a limit is a security requirement.
- No half-built features and no "UI slop". New pages use the existing components and tokens, and look like their neighbours.
- No dead code. A hook, endpoint or helper with no caller is either wired up or deleted.

## Rules the code must keep

- **Layers.** Handler → service → repository, as in `code-structure.md`. Handlers do not write audit records. Repositories take `context.Context` first. Database models are never serialised: responses go through DTOs.
- **Arch tests.** `go test ./tests/arch` enforces these rules. Allow-lists in it may only shrink.
- **Migrations.** They are create-only until the v0.2.0 tag. To change a table, edit its original `NNN_create_<table>_table.go` and the matching GORM model in place. Only a brand-new table gets a new migration, appended to `internal/platform/runner/migration.go`. After v0.2.0 every schema change is a new forward migration.
- **Route snapshot.** `internal/server/testdata/route_authz.golden` records every route's middleware chain. If it changes, the diff must contain only the routes you meant to change.
- **Errors.** A resource the caller may not see answers 404 `apperror.NewNotFound("X")`, never "forbidden", so the response can't confirm that the resource exists.
- **Secrets.** `gitleaks` runs on commit and in CI. Test fixtures that look like secrets need a `.gitleaksignore` entry with a reason.

## Checks before a PR

Go:

```bash
gofmt -l .
go vet ./...
go test ./internal/<touched packages>/...
go test ./tests/arch ./internal/server ./internal/app ./cmd/server
go test -tags integration -run 'TestYourNewTest' ./tests/integration/...
go vet -tags integration ./tests/integration/... && go vet -tags e2e ./tests/e2e/
```

Frontends (`web/console`, `web/identity`):

```bash
npx tsc -b --noEmit
npm run lint
npx vitest run
npm run build
```

CI (`.github/workflows/ci.yml`) runs everything on every PR, including the full integration suite against real Postgres and Redis and the e2e tier. The required check is **CI gate**.

## Updating a ticket

Update the ticket in the same PR as the fix:

1. Set the `| Status |` row to `✅ Done`, or to `🟨 Partial (<what is left>)`.
2. Append a section with what changed: files, test names, and anything left open.

   ```markdown
   ## Fix 2026-12-05
   ```

3. Rebuild the index:

   ```bash
   python3 docs/planning/backlog/_tools/build_index.py
   ```

`_tools/apply_updates.py <file>` applies the same change from a notes file. Each block in the file uses this format:

```
## <ID> — Status: ✅ Done
## Fix <date>
<body>
```

## Commits and PRs

- Use conventional commits with the ticket or decision id, e.g. `fix(oauth): … (OAU-014)`.
- Branch from `main`, open a PR into `main`, and let CI pass before merging.
- Say in the PR what you could not run, and the risks.

## What is not here

Some findings are about other repositories, the public demo deployment, or the maintainers' machines, and are still open. They are tracked privately, so the backlog does not point at a live weakness. If you find a security problem, follow [SECURITY.md](../../SECURITY.md) rather than opening a public ticket.
