# ARC-016: Architecture rules are prose only — nothing in CI enforces layering, boundaries, size, globals or dead code

| Field | Value |
|---|---|
| Status | 🟨 Partial (rows 1–9, 12, 13 enforced in `.golangci.yml` and `tests/arch` with shrinking allow-lists and gated in CI; left: row 10, row 11 semgrep (R10 `json.NewEncoder`), row 14 web lint, and `paralleltest` (R24), which waits for R15) |
| Type | Architecture · Tech debt |
| Severity | Medium |
| Confidence | Confirmed |
| Component | `.golangci.yml`, `Makefile`, `.github/workflows/ci.yml`, `codecov.yml`, (new) `tests/arch/` |

## Summary
Every convention in `docs/contributing` is enforced by review only. `.golangci.yml` enables `govet` and `staticcheck` and nothing else. Security scanning (gosec, semgrep, gitleaks) exists, but no structural check does. The tooling to enforce the architecture is already present: `golangci-lint` 2.11 and `deadcode` are installed on the dev machine, and semgrep runs in `security.yml`. A scratch depguard config written for this audit (kept outside the repo) found 151 boundary violations in seconds. `deadcode ./cmd/server` reports 81 unreachable functions. This ticket is the multiplier for all the others: without it, every fix regresses.

## Evidence
`.golangci.yml:1-9` (entire file):
```yaml
version: "2"

run:
  timeout: 5m

linters:
  enable:
    - govet
    - staticcheck
```
`Makefile:51-57`:
```make
	go vet ./...
staticcheck:
	go install honnef.co/go/tools/cmd/staticcheck@v0.7.0
	staticcheck ./...
lint: vet staticcheck
```
By contrast, `internal/setup/seeder/004_permission_enforcement_test.go` is the one existing architecture-style test: it regex-matches every `PermissionMiddleware([]string{…})` literal against the seeded catalog. This proves the team will accept tests of this kind.

## Target pattern
TARGET-ARCHITECTURE "Enforced by" column. Linters run with `issues.new-from-rev` (a ratchet), so existing debt is visible but new debt fails. Arch tests live in `tests/arch` (build tag `arch`, run in CI) and use shrinking allow-lists.

## Checklist
| # | Mechanism | Covers rule(s) | Current | Status |
|---|---|---|---|---|
| 1 | golangci `depguard`: platform-is-domain-agnostic, sibling-domain deny with kernel allow-list, handlers-no-gorm, services-no-transport, domain-no-config | R1–R3, R6, R7, R20 | absent (scratch run: 151 issues) | ✅ Done |
| 2 | golangci `forbidigo`: `fmt.Errorf`/`errors.New` in `service_*.go`; `os.Getenv` outside config; ctx-less `slog`; package `Set*` funcs; `go` in `internal/app` | R7, R13, R15, R19, R20 | absent | ✅ Done |
| 3 | golangci `funlen`, `gocyclo`, `gocognit`, `revive` (`argument-limit`, `file-length-limit`) | R21 | absent | ✅ Done |
| 4 | golangci `dupl`, `gocritic` (`captLocal`), `goconst`, `contextcheck`, `sloglint`, `paralleltest` | R18, R23, R13, R24 | absent | 🟨 Partial (no `paralleltest`) |
| 5 | CI step `deadcode ./cmd/server` + ban `lint:ignore U1000` | R22 | absent (81 findings, 9 suppressions) | ✅ Done |
| 6 | `tests/arch/tables_test.go` — one struct per table, no foreign `Table("…")` | R4 | absent | ✅ Done |
| 7 | `tests/arch/repo_ctx_test.go` — repo methods ctx-first | R8 | absent | ✅ Done |
| 8 | `tests/arch/globals_test.go` — package-level mutable vars allow-list | R15 | absent | ✅ Done |
| 9 | `tests/arch/files_test.go` — file-role allow-list, DTOs only in `types.go`, test name mirrors source | R5, R24 | absent | ✅ Done |
| 10 | Route-inventory test (`chi.Walk`) for step-up/audit; gRPC tenant-boundary test | R16, R17 | absent | ⬜ Todo |
| 11 | Semgrep rules: `_, span := …Start(`, `otel.Tracer("service")`, `resp.Error(…, err.Error())`, `json.NewEncoder(w)` outside allowed files | R9, R10, R13 | absent (semgrep CI exists) | ⬜ Todo |
| 12 | `codecov.yml` ignore list gated by "no cc > 5" arch test | R25 | ignore list claims "no branching" | ✅ Done |
| 13 | Docs path checker | R27 | absent | ✅ Done |
| 14 | Web: eslint `no-restricted-imports` (`pages/**` ↛ `services/api`), duplicate-file check across `web/console` and `web/identity` | R28 | absent | ⬜ Todo |
| 15 | `setup/seeder/004_permission_enforcement_test.go` | permission literals ↔ catalog | present | ✅ Done |

## How to enforce going forward
This ticket *is* the enforcement. Land rows 1–5 first as a single `.golangci.yml` + CI PR with `new-from-rev`. Add the arch tests one at a time with today's allow-lists. A test may only ever delete entries from its allow-list.

## Related
All other ARC tickets · ARC-015 (docs must name the enforcement)

## Fix 2026-11-28
Branch commit 9f09749d. New `tests/arch/arch_test.go` and `tests/arch/allowlist_test.go`. They parse `internal/` with `go/parser` (no `go list`) and run in well under a second:
- `TestOnlyTheMinterMintsAccessTokens`: only `internal/platform/jwt` may reference `GenerateAccessToken*`. Empty allow-list.
- `TestPlatformImportsOnlyPlatform` (R2): 7 allowed edges.
- `TestDomainsDoNotImportSiblings` (R3): the kernel is auditlog, authevent, event, secpolicy, shared and authctx. 25 allowed edges.
- `TestOneStructPerTable` (R4): 78 allowed table/package pairs.
`ratchet()` fails on any new violation and also on any allow-list entry that no longer occurs, so the lists can only shrink. Deviation from the ticket: there is no `arch` build tag. The tests are cheap, so the normal test run includes them and no CI change is needed. Not done: depguard and the other linters (out of scope by instruction), and the R5/R8/R15/R25 arch tests.

Rows 6 (R4, now also raw `Table()` use), 8 (R15, setters), 13 (docs paths) → ✅ Done; row 5 → 🟨 (U1000 ban as a test; the `deadcode` CI step is not added).

## Fix 2026-12-06

New ratchets in `tests/arch/adr0005_test.go`, each may only shrink: `TestWithTxMethodsOnlyShrink` (limit 212), `TestAdapterLinesOnlyShrink` (limit 3,237 non-test lines in `internal/app/adapters_*.go`) and `TestPortsDoNotMentionGorm` (allow-list of the 39 `deps.go` interfaces that still mention `*gorm.DB`). A count below its limit also fails until the limit is lowered, so a fix records itself. `TestTransactionsCarryContext` now accepts `database.Conn(ctx, db)` as binding ctx (it returns a ctx-bound handle). The R4 allow-list loses `users in internal/authn`.

## Fix 2026-12-06

Rows 1–5, 7, 9 and 12, as one change to `.golangci.yml`, `tests/arch` and CI. No production code changed: every current violation is recorded in an allow-list that may only shrink, and each entry names the ticket that removes it.

**Linters (`.golangci.yml`).** New: `depguard` rules `handlers-no-data-access` (R6: no `gorm`/`platform/database` in `handler_*.go`), `services-no-transport` (R7: no chi, `platform/response` or gRPC in `service_*.go`) and `domain-no-config` (R20); `forbidigo` (R7: `fmt.Errorf`/`errors.New` in domain `service_*.go`; R13: ctx-less `slog.*` in domain packages); `funlen` 80 lines, `gocyclo` 15, `gocognit` 20, `revive` `argument-limit` 6 and `file-length-limit` 800 (R21); `gocritic` captLocal (R23); `goconst` (R23); `dupl` (R18); `contextcheck` and `sloglint` (ctx variant, no `"err"` key) (R13). R2 and R3 stay in `tests/arch` (`TestPlatformImportsOnlyPlatform`, `TestDomainsDoNotImportSiblings`), whose allow-lists are stricter than a depguard deny list. `issues.max-issues-per-linter`/`max-same-issues` are 0 and `uniq-by-line` is off, so no finding is hidden. Today's findings are 583 exclusion rules at the end of the file (ARC-013: 268, ARC-008: 148, ARC-012: 57, ARC-020: 44, ARC-007: 40, ARC-005: 16, ARC-019: 10): one linter and one file each, pinned by the function, identifier, import or call kind in the message, so a new finding in a listed file still fails. `exclusions.warn-unused` reports an entry that no longer matches.

**Ratchet on the lint allow-list.** `tests/arch/lint_allowlist_test.go` `TestLintAllowListOnlyShrinks`: every entry names a ticket, covers one linter in one file and has `text`; the count must equal `lintAllowListSize` (583), so adding fails and deleting requires lowering the limit.

**Arch tests.**
- R5 `TestFileRolesHoldOnlyTheirCode` (`file_roles_test.go`): `*DTO` types only in `types.go`, `*Handler` methods only in `handler_*.go`, `Validate` only in `validation_*.go`, no branching function in `deps.go`/`foundation.go`. 49 entries (ARC-019).
- R8 `TestRepositoryQueriesBindContext` (`repo_ctx_test.go`): a repository method uses `r.db`/`r.DB()` only through `WithContext`, `database.Conn` or a nil check. 0 entries; ctx-first stays `TestRepositoryMethodsTakeContextFirst`.
- R25 `TestCoverageIgnoredWiringHasNoBranching` (`wiring_complexity_test.go`): while `cmd/server` or `internal/app` is in `codecov.yml` `ignore`, no function there exceeds cyclomatic 5. 8 entries (ARC-011).
- R22 `TestNothingUnreachableFromTheServer` (`deadcode_ratchet_test.go`): runs `deadcode ./cmd/server`. 46 entries (ARC-018). Skips without the tool unless `ARCH_REQUIRE_DEADCODE=1`.

New allow-lists are in `tests/arch/allowlist_arc016_test.go`; existing ratchets are unchanged.

**CI gate.** The Lint job (already in `needs` of **CI gate**) installs golangci-lint v2.11.4, runs it, and fails if a full run prints `Skipped 0 issues by rules` (a stale entry). It then runs `go test ./tests/arch/...` with `deadcode` (`golang.org/x/tools` v0.53.0) and `ARCH_REQUIRE_DEADCODE=1`. Docs: `docs/contributing/working-on-the-backlog.md`.

Left open: row 10 (not re-checked here), row 11 semgrep (R10 `json.NewEncoder(w)`, 11 sites), row 14 (web), and `paralleltest`, which would flag almost every test until R15 removes the package globals.
