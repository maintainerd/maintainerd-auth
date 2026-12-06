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

## Engineering standard

The repo enables the `ponytail` Claude Code plugin in `.claude/settings.json`, so agents work in its "lazy senior developer" mode. If an agent's environment cannot load the plugin, it follows the same standard from this list:

- **Smallest complete change.** Solve the whole problem with the least new code. Before writing anything, list every place the change must reach: callers, tests, fixtures, config, docs and exports. That list is the scope; extra features are not.
- **Reuse first.** Prefer, in this order:
  1. something that already exists in this codebase, used the way the surrounding code uses it;
  2. the standard library or platform;
  3. an installed dependency.

  Never add a dependency for a few lines.
- **No speculative code.** No abstraction, wrapper, option or "for later" code that nobody asked for. Deleting code beats adding it. Keep the existing layers, interfaces and conventions.
- **Fix bugs once, at the root.** Before editing a function, find every caller, then fix the shared code once. Code you move keeps its error handling and validation.
- **Every non-trivial branch gets a test.** That includes loops, parsers, and security or money logic.
- **Known limits are written down.** Mark a shortcut in the code as `shortcut: <the limit>, <when to upgrade>`.
- **Never cut corners on:**
  - validation at trust boundaries;
  - error handling that prevents data loss;
  - security;
  - accessibility;
  - anything the ticket asks for.
- **Comments explain why.** Write only the reason the code cannot show, in one line.
- **Report plainly.** End a PR description with what you skipped or did not check, and any risk a reviewer must know.

Before opening a PR, review your own diff for correctness, security, simplicity, and whether every line is needed. Use the `/code-review` and `/security-review` commands if your environment has them.

## Rules the code must keep

- **Layers.** Handler → service → repository, as in `code-structure.md`. Handlers do not write audit records. Repositories take `context.Context` first. Database models are never serialised: responses go through DTOs.
- **Cross-domain access ([ADR-0005](../adr/0005-narrow-ports-shared-kernel.md)).**
  - Ports list only the calls the consumer makes.
  - Shared read types live in `internal/shared`; never copy a whole model.
  - Transactions travel in the context (`database.RunInTx` / `database.Conn`), so no port takes a `*gorm.DB`.
  - Cross a domain through its service, not its repository.
- **Arch tests and lint rules (ARC-016).** Two places enforce the rules in
  `TARGET-ARCHITECTURE.md`; both carry today's violations in allow-lists that
  may only shrink. A new violation fails CI, and so does an entry that no
  longer occurs, so a fix also deletes its entry. Every entry names the ticket
  that removes it.
  - `go test ./tests/arch` checks imports, file roles (R5), repository context
    (R8), coverage-ignored wiring complexity (R25) and more. CI's Lint job also
    runs it with `deadcode` installed and `ARCH_REQUIRE_DEADCODE=1`, which adds
    the R22 unreachable-code ratchet.
  - `golangci-lint run` (`.golangci.yml`) adds depguard file-role layering
    (R6, R7, R20), forbidigo (R7 service errors, R13 ctx-less `slog`), size
    and complexity (R21: `funlen` 80 lines, `gocyclo` 15, `gocognit` 20,
    `revive` 6 arguments and 800-line files), `gocritic` captLocal, `goconst`,
    `dupl`, `contextcheck` and `sloglint`. TST-024 case 8 adds `gosec`,
    `errorlint` and `forcetypeassert` (tests are exempt from `gosec` and
    `forcetypeassert`). Today's findings are the exclusion rules at the end of
    the file: one linter, one file, pinned by text (and, for the TST-024
    entries, by source line), with the owning ticket in a comment (`# ARC-0nn`,
    `# DAT-0nn` or `# TST-0nn`, plus the reason for a gosec entry). When you fix one, delete its entry and lower
    `lintAllowListSize` in `tests/arch/lint_allowlist_test.go`; CI fails on an
    entry that no longer matches. Never add an entry: fix the finding.
- **Migrations.** They are create-only until the v0.2.0 tag. To change a table, edit its original `NNN_create_<table>_table.go` and the matching GORM model in place. Only a brand-new table gets a new migration, appended to `internal/platform/runner/migration.go`. After v0.2.0 every schema change is a new forward migration.
- **Route snapshot.** `internal/server/testdata/route_authz.golden` records every route's middleware chain. If it changes, the diff must contain only the routes you meant to change.
- **Errors.** A resource the caller may not see answers 404 `apperror.NewNotFound("X")`, never "forbidden", so the response can't confirm that the resource exists.
- **Secrets.** `gitleaks` runs on commit and in CI. Test fixtures that look like secrets need a `.gitleaksignore` entry with a reason.

## Checks before a PR

Go:

```bash
gofmt -l .
go vet ./...
golangci-lint run            # v2.11.4; on a full run a stale allow-list entry prints "Skipped 0 issues by rules"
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
