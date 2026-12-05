# TST-024: No DAST; SAST has no project-specific rules and golangci-lint enables only govet and staticcheck

| Field | Value |
|---|---|
| Status | 🟨 Partial (cases 1–2, 5, 8–9) |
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
| 8 | golangci-lint: enable `gosec`, `errcheck`, `bodyclose`, `noctx`, `contextcheck`, `errorlint`, `forcetypeassert`, `nilerr`, `sqlclosecheck`, `rowserrcheck`, `exhaustive` | baseline with `//nolint` justifications | ⬜ Todo |
| 9 | Re-evaluate the gosec exclusions G101 and G115 per path rather than globally | — | ⬜ Todo |

## Harness / tooling needed
- `zaproxy/action-baseline` and `zaproxy/action-api-scan` in the nightly workflow against TST-014.
- `.semgrep/` with local rules, run alongside `semgrep ci` (`--config .semgrep/`).

## Done when
- [ ] The nightly ZAP job runs with a triaged rules file
- [ ] Custom Semgrep rules 3–7 are blocking on PRs
- [ ] The extended golangci linters are enabled

## Related
TST-004, TST-006, TST-010, TST-014, TST-025.

## Fix 2026-11-28 (sweep 3)
- Cases 3–7: `.semgrep/maintainerd.yml`. Blocking (ERROR): request authentication must use `ValidateAccessTokenWithContext` in middleware/server (clean today), and no `http.DefaultClient` / `http.Get|Head|Post|PostForm` in non-test `internal/` code (clean today). Advisory (WARNING): `==`/`!=` on secret/verifier/otp/signature/mac identifiers, log attributes named like credentials, and the conditional-assertion shape (TST-027 case 6). `security.yml` Semgrep job runs the ERROR set blocking and the WARNING set advisory.
- Not run locally (no semgrep binary; pulling the image was not done). If the first CI run reports a rule syntax problem, fix the rule rather than dropping the step.

Left open: cases 1–2 (ZAP baseline/API scan need a deployed stack, not the in-process harness), 5 (GORM tenant-scope heuristic), 8–9 (golangci linters and per-path gosec exclusions: linters cannot be run here, so enabling them would land unverified).

## Fix 2026-12-03
Not advanced: ZAP baseline/API scans need a deployed stack and the ZAP image; more golangci linters (8–9) cannot be verified here (no linters may run). Case 5 (GORM tenant-scope heuristic) is largely superseded on main by the `TenantScope` arch rules in `tests/arch`; check them against the ticket before writing a Semgrep rule.
