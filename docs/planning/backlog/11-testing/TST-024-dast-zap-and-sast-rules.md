# TST-024: No DAST; SAST has no project-specific rules and golangci-lint enables only govet and staticcheck

| Field | Value |
|---|---|
| Status | 🟨 Partial (cases 1–2: ZAP baseline/API scans need a deployed stack and the nightly ZAP job, owner/CI work tracked with TST-023; case 8 linters are all enabled, their baseline allow-list in `.golangci.yml` still has to shrink) |
| Type | CI gate |
| Severity | Medium |
| Tier | DAST/SAST |
| Component | `.github/workflows/security.yml`, `.github/workflows/ci.yml` (gosec), `.golangci.yml`, `.semgrepignore`, `docs/openapi.yaml` |

## Summary
Static coverage is broad: CodeQL for Go and JS/TS (security-extended), Semgrep Cloud, gitleaks, govulncheck, and gosec in the lint job. Nothing tests the **running** system for header, cookie, CORS, error-leak or injection regressions; that is what ZAP baseline and API scans do cheaply.

The static tools also only use generic rules. This codebase has its own sharp edges, and a handful of custom Semgrep rules would block whole bug classes:
- the untyped JWT validator used in middleware (TST-004);
- raw `tx.Where("token = ?")` lookups without a tenant predicate (TST-010);
- `http.DefaultClient` or `http.Get` bypassing the SSRF-safe clients (TST-006).

## Current state
- `security.yml`: CodeQL (Go), CodeQL (JS/TS), Semgrep (`semgrep ci`, cloud rules), gitleaks, govulncheck. **No DAST job.**
- `.golangci.yml` enables only `govet` and `staticcheck`.
- `ci.yml` gosec: `-exclude=G101,G115 -exclude-dir=internal/platform/gen`.
- No `*zap*` config anywhere in the workspace.

## Test cases
| # | Case (given / when / then) | Asserts | Status |
|---|---|---|---|
| 1 | ZAP baseline (passive) against the identity UI, the console UI, and the public and internal API hosts of the TST-014 stack | no High; Mediums triaged in `.zap/rules.tsv` | ⬜ Todo |
| 2 | ZAP API scan driven by `docs/openapi.yaml` with an authenticated context (bearer from a seeded admin) | no High; no 5xx with stack traces; no reflected input | ⬜ Todo |
| 3 | Semgrep rule: in `internal/platform/middleware` and `internal/server`, `jwt.ValidateTokenWithContext(` is forbidden; use `ValidateAccessTokenWithContext` | flags `multi_issuer_middleware.go:107` today | ⬜ Todo |
| 4 | Semgrep rule: `http.DefaultClient`, `http.Get(` or `&http.Client{}` without the safe transport in non-test code under `internal/` | — | ⬜ Todo |
| 5 | Semgrep rule: GORM `Where(` on a tenant-owned model without `tenant_id` in the same chain (heuristic, advisory) | — | ⬜ Todo |
| 6 | Semgrep rule: `==` comparison of strings named `*secret*`, `*code*`, `*otp*`, `*verifier*`; require `subtle.ConstantTimeCompare` | — | ⬜ Todo |
| 7 | Semgrep rule: logging calls containing `password`, `secret`, `token`, `code_verifier` or `Authorization` values | — | ⬜ Todo |
| 8 | golangci-lint: enable `gosec`, `errcheck`, `bodyclose`, `noctx`, `contextcheck`, `errorlint`, `forcetypeassert`, `nilerr`, `sqlclosecheck`, `rowserrcheck`, `exhaustive` | baseline with `//nolint` justifications | ✅ Done (baseline allow-list) |
| 9 | Re-evaluate the gosec exclusions G101 and G115 per path rather than globally | — | ⬜ Todo |

## Harness / tooling needed
- `zaproxy/action-baseline` and `zaproxy/action-api-scan` in the nightly workflow against TST-014.
- `.semgrep/` with local rules, run alongside `semgrep ci` (`--config .semgrep/`).

## Done when
- [ ] The nightly ZAP job runs with a triaged rules file
- [ ] Custom Semgrep rules 3–7 are blocking on PRs
- [x] The extended golangci linters are enabled

## Related
TST-004, TST-006, TST-010, TST-014, TST-025.

## Fix 2026-11-28 (sweep 3)
- Cases 3–7: `.semgrep/maintainerd.yml`. Blocking (ERROR): request authentication must use `ValidateAccessTokenWithContext` in middleware/server (clean today), and no `http.DefaultClient` / `http.Get|Head|Post|PostForm` in non-test `internal/` code (clean today). Advisory (WARNING): `==`/`!=` on secret/verifier/otp/signature/mac identifiers, log attributes named like credentials, and the conditional-assertion shape (TST-027 case 6). `security.yml` Semgrep job runs the ERROR set blocking and the WARNING set advisory.
- Not run locally (no semgrep binary; pulling the image was not done). If the first CI run reports a rule syntax problem, fix the rule rather than dropping the step.

Left open: cases 1–2 (ZAP baseline/API scan need a deployed stack, not the in-process harness), 5 (GORM tenant-scope heuristic), 8–9 (golangci linters and per-path gosec exclusions: linters cannot be run here, so enabling them would land unverified).

## Fix 2026-12-03
Not advanced: ZAP baseline/API scans need a deployed stack and the ZAP image; more golangci linters (8–9) cannot be verified here (no linters may run). Case 5 (GORM tenant-scope heuristic) is largely superseded on main by the `TenantScope` arch rules in `tests/arch`; check them against the ticket before writing a Semgrep rule.

## Fix 2026-12-05
- Case 9: `ci.yml` gosec no longer passes `-exclude=G101,G115`. Every one of the 45 sites gosec v2.22.8 reports for those rules (39 G101 on protocol identifiers, URNs, header/cookie/context-key names, AAD purpose labels and an email template; 6 G115 on bounded conversions: gRPC page metadata, argon2 parameters of our own stored hash, the capped webhook backoff shift, the TOTP period) carries `#nosec <rule> -- <reason>`. Verified locally with the CI's exact command and gosec v2.22.8: zero findings.
- Case 8: `.golangci.yml` enables `bodyclose`, `noctx`, `nilerr`, `exhaustive` (`default-signifies-exhaustive`), `sqlclosecheck`, `rowserrcheck` (`errcheck` is already in the v2 default set). Non-test code is clean under golangci-lint v2.11.4 (the CI version): `idp.TestConnection` and `cmd/server` healthcheck now pass a context, the gRPC listener uses `net.ListenConfig`, and 11 deliberate nil-on-error returns plus the context-less client-JWKS fetch carry `//nolint:<linter> // <reason>`. Tests are exempt from `bodyclose`/`noctx` (httptest servers). Not enabled, with their non-test counts today: `gosec` inside golangci (163; gosec already runs as its own step), `contextcheck` (121), `forcetypeassert` (29), `errorlint` (28).
- Case 5: superseded by `tests/arch` `TestTenantOwnedRepositoriesUseTenantScope` and `TestTenantOwnedRepositoriesPromoteNoUnscopedByUUID` (MTN-005, R3): every exported method of a repository over a model with a `TenantID` must apply `database.TenantScope`/`TenantScopeOn` or be in a reasoned, shrink-only allow-list. That is an AST rule over the whole repository layer, blocking, and stricter than a Semgrep same-chain heuristic.

Findings for the owner (annotated, behaviour unchanged): three of the nil-on-error returns are security fail-opens: `authn/service_login_lockout.go` (a lockout-store error skips the lockout check), `mfa/service_mfa.go` `GetMFAPolicy` (an unreadable or malformed policy falls back to the default policy), `platform/security/threat.go` (registration rate limit off when the limiter store errors). Also pre-existing and untouched: the default golangci linters already report 18 issues on main (`staticcheck` QF1001/SA1019 ×10, `unused` ×4, `errcheck` ×3 in tests, `ineffassign` ×1), so the lint job fails before and after this change.

**Tests:** `golangci-lint run ./...` (v2.11.4), `gosec -exclude-dir=internal/platform/gen ./...` (v2.22.8); unit `./internal/idp ./cmd/server ./internal/server ./internal/platform/grpcutil ./internal/platform/security ./internal/webhook ./tests/arch`.

**DB:** none

## Fix 2026-12-06
Case 8, second pass: `.golangci.yml` now enables `gosec`, `errorlint` and `forcetypeassert`. `contextcheck` was already enabled by ARC-016 (#107) with 44 `# ARC-008` entries, so it needed nothing here. Only config, the allow-list ratchet and docs changed; no Go code under `internal/` or `cmd/`.

Findings under golangci-lint v2.11.4 (the CI version), before the allow-list:

| Linter | Non-test | Tests | Allow-list entries |
|---|---|---|---|
| `gosec` | 136 (G120 ×107, G706 ×23, G704 ×5, G705 ×4, G703 ×1, G204 ×1) | 80 | 33, `# TST-024` |
| `errorlint` | 27 | 0 | 22: 6 `# DAT-020` (`repository_*.go`, `== gorm.ErrRecordNotFound`), 16 `# ARC-007` |
| `forcetypeassert` | 29 | 157 | 19, `# TST-024` |

- **Allow-list.** 74 entries appended to `linters.exclusions.rules`, in the #107 form: one linter, one file, the ticket in the line comment. Each is pinned by its message (gosec: its rule id) **and** by the exact source lines, so a new finding in a listed file still fails (checked by adding an unchecked assertion to `user/validation_user.go`). Every gosec entry carries its reason. `tests/arch/lint_allowlist_test.go` `lintAllowListSize` 583 → 657, and its ticket pattern accepts `TST-`. The stale-entry gate in CI (`Skipped 0 issues by rules`) applies to the new entries too.
- **Tests.** `_test.go` files are exempt from `gosec` and `forcetypeassert` by a documented scoping rule: a failed assertion panics and fails the test, and gosec flags fixture credentials, temp files and httptest URLs.
- **gosec triage, no security bug found.** The bundled gosec has taint rules the pinned CLI step (v2.22.8) does not. G120 (`ParseForm` without `MaxBytesReader`): every plane mounts `RequestSizeLimitMiddleware(1 MiB)` in `server/router.go` `mountCommonMiddleware`. G706 (log injection): logs go through `slog.NewJSONHandler`, which escapes values; request strings already pass through `logging.Sanitize`. G704 (SSRF): the captcha URL is operator config; webhooks go through `ValidateDeliveryURL` and `SafeDeliveryClient`; the client `jwks_uri` fetch validates the IP at dial time on every hop. G705 (XSS): the logo is restricted to PNG/JPEG/WebP on upload, the avatar sets its own CSP sandbox, SAML metadata and event exports have fixed types, and `nosniff` and CSP are global. G703/G204 are in the developer tool `scripts/mutate`.

Left open (shrink the list): the 16 ARC-007 and 6 DAT-020 `errorlint` sites (`errors.Is`/`errors.As`); the 19 `forcetypeassert` sites (use `, ok`); the 33 gosec entries become in-code `#nosec <rule> -- <reason>` annotations, as case 9 did, when the owning packages are not being refactored. Each fix deletes its entry and lowers `lintAllowListSize`.

**Tests:** `golangci-lint run` (v2.11.4, full run, 0 issues, no stale entry), `go vet ./...`, `go test ./tests/arch/...` (`TestLintAllowListOnlyShrinks` passes; `TestCoverageIgnoredWiringHasNoBranching` fails the same way on `main`, unrelated).

**DB:** none
