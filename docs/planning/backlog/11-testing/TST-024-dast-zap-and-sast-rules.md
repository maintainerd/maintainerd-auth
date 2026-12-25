# TST-024: No DAST; SAST has no project-specific rules and golangci-lint enables only govet and staticcheck

| Field | Value |
|---|---|
| Status | ✅ Done |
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
| 1 | ZAP baseline (passive) against the identity UI, the console UI, and the public and internal API hosts of the TST-014 stack | no High; Mediums triaged in `.zap/rules.tsv` | ✅ Done (nightly `dast.yml`; Mediums triaged in `.zap/rules.tsv` / `.zap/known-alerts.tsv`) |
| 2 | ZAP API scan driven by `docs/openapi.yaml` with an authenticated context (bearer from a seeded admin) | no High; no 5xx with stack traces; no reflected input | ✅ Done (nightly `dast.yml`, admin bearer on the control plane) |
| 3 | Semgrep rule: in `internal/platform/middleware` and `internal/server`, `jwt.ValidateTokenWithContext(` is forbidden; use `ValidateAccessTokenWithContext` | flags `multi_issuer_middleware.go:107` today | ✅ Done (blocking) |
| 4 | Semgrep rule: `http.DefaultClient`, `http.Get(` or `&http.Client{}` without the safe transport in non-test code under `internal/` | — | ✅ Done (blocking) |
| 5 | Semgrep rule: GORM `Where(` on a tenant-owned model without `tenant_id` in the same chain (heuristic, advisory) | — | ✅ Done (`tests/arch` tenant-scope tests, blocking) |
| 6 | Semgrep rule: `==` comparison of strings named `*secret*`, `*code*`, `*otp*`, `*verifier*`; require `subtle.ConstantTimeCompare` | — | ✅ Done (blocking) |
| 7 | Semgrep rule: logging calls containing `password`, `secret`, `token`, `code_verifier` or `Authorization` values | — | ✅ Done (blocking) |
| 8 | golangci-lint: enable `gosec`, `errcheck`, `bodyclose`, `noctx`, `contextcheck`, `errorlint`, `forcetypeassert`, `nilerr`, `sqlclosecheck`, `rowserrcheck`, `exhaustive` | baseline with `//nolint` justifications | ✅ Done (baseline allow-list) |
| 9 | Re-evaluate the gosec exclusions G101 and G115 per path rather than globally | — | ✅ Done (per-site `#nosec`) |

## Harness / tooling needed
- `zaproxy/action-baseline` and `zaproxy/action-api-scan` in the nightly workflow against TST-014.
- `.semgrep/` with local rules, run alongside `semgrep ci` (`--config .semgrep/`).

## Done when
- [x] The nightly ZAP job runs with a triaged rules file
- [x] Custom Semgrep rules 3–7 are blocking on PRs (case 5 as an arch test)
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

## Fix 2026-12-07
Cases 1–2. They did not need a deployed stack: the **ZAP (baseline + API scan)** job of `.github/workflows/dast.yml` (nightly and `workflow_dispatch`) builds the release image from the commit and starts it inside the job (`tests/load/stack/`: production mode behind an nginx TLS edge, Postgres 17 over TLS, Redis 7, images pinned by digest), seeded through the real API with generated credentials. `.zap/scan.sh` then runs the pinned `zaproxy/zap-stable:2.17.1` image on the stack network:
- baseline (spider + passive) of `https://console.stack.test/` and `https://identity.stack.test/`;
- API scans (passive + active) driven by `docs/openapi.yaml`, split per origin by `.zap/openapi_planes.py` (ZAP sends a document to one target): the control plane as the seeded admin (acr=2; the seed raises the tenant's access-token lifetime and step-up window to 60 min), the management port with no token, and the data plane last as a dedicated user, because its self-service routes (logout, sessions) end the scanning session. A first run that scanned the data plane first had its admin session revoked part-way, and the control plane was then scanned unauthenticated.
- `.zap/gate.py` fails the job on any High/Medium alert that is neither a documented false positive (`.zap/rules.tsv`, a reason required; `OUTOFSCOPE` lines scope one to a URL) nor a real finding listed with its ticket (`.zap/known-alerts.tsv`, as `expected-failures.json` does for conformance). HTML/JSON/Markdown reports and `findings.*` are the `zap-reports` artifact; on `main`, an alert new since the previous run opens or comments on the issue "Nightly ZAP regression". Docs: `docs/operations/dast.md`.

Local run (Docker, `ZAP_API_MINUTES=10`), alerts per scan before triage:

| Scan | High | Medium | Low |
|---|---|---|---|
| baseline-console | 0 | 2 | 3 |
| baseline-identity | 0 | 2 | 2 |
| api-auth_8080 (control plane, admin) | 1 | 1 | 3 |
| api-auth_8082 (management) | 0 | 0 | 1 |
| api-api.stack.test (data plane, user) | 0 | 2 | 5 |

Gate: 0 new; 6 known (PLT-040); 2 false positives. Triage:
- **PLT-040** (filed): CSP `img-src … https:` (10055-4) and `style-src 'unsafe-inline'` (10055-6) on both SPA origins, Medium, in `known-alerts.tsv`; no HSTS on SPA responses in production (10035) and no `nosniff` on `/config.js` (10021), Low. In `internal/webui`, so not fixed here.
- **PLT-041** (filed): a NUL byte in a list filter (`auth-events`, `roles`, `tenants`, `webhook-endpoints`) reaches Postgres and answers 500 (100000-2, Low). No stack trace or SQL in the body.
- False positive, `OUTOFSCOPE` on its URL only: SQL Injection (40018, High) on `POST /webhook-endpoints` `url`. The boolean diff came from the tenant's 50-endpoint cap (201 before it, 429 after); by hand, the `AND 1=1`, `OR 1=1` and `AND 1=2` variants all answer the same 400, and all 50 endpoints ZAP created stored the clean URL.
- False positive, `OUTOFSCOPE`: Weak Authentication Method (10105, Medium) on the internal plane's `/oauth/introspect`: `client_secret_basic`, flagged only because the CI stack reaches that plane over plain HTTP.
- Low false positives kept visible as `INFO` with their reason: Private IP Disclosure (i18n placeholder CIDR; the user's own session IP), Timestamp Disclosure (OIDC `updated_at`), Cookie No HttpOnly on `__Host-csrf` (double-submit token, must be readable), Debug Error Messages on `/openapi.json` (a response description).
- No reflected input and no 5xx with a stack trace were reported.

Not run in CI yet: the workflow was checked with actionlint and every step was run locally; the first scheduled run is the real check (runner speed, the 20-minute active-scan cap).

**Tests:** `actionlint` 1.7.12 with shellcheck; `.zap/scan.sh` end to end against the local stack (twice); `gate.py` negative check (a 40018 on another URL fails the gate); `regressions.py` on synthetic before/after findings.

**DB:** none

## Fix 2026-12-25
The scan of run 51780282218 found two things.

- **`GET /openapi.json` answered 500 on the control and management ports.** The nights of 2026-12-24 and 25 both show it. An edit of 2026-12-23 had put the `search` parameter inside `include_total` in `docs/openapi.yaml`, so the document had duplicate keys and did not parse. The route tests read the spec into a struct that skips `components`, so they passed. The spec is repaired and `TestServeOpenAPISpecServesTheWholeSpec` calls the route itself. ZAP reported the 500 as a warning, which does not fail the job.
- **SQL injection on `GET /users?page=2/2` (High, failed the job): false positive.** `page` goes through `strconv.Atoi` and never reaches SQL as text; the differing answer was a 429 from the management rate limit, which the active scan passes. The scan stack now runs without that limit (`MANAGEMENT_TENANT_RATE_LIMIT_PER_MINUTE=0` in `tests/load/stack/compose.yml`), so the rule stays active on `/users`.

## Fix 2026-12-26

- **Cases 6 and 7 block.** The constant-time rule matched any name that contains `otp` or `secret`, such as `UserOTPID`; it now needs the name to end in one (or in its hash or digest). The credential-log rule accepts `security.RedactedOTP(...)`. Both are ERROR with no finding in 860 files; a scratch file with five bad lines is flagged on all five. The conditional-assertion rule (TST-027) stays advisory: most of its hits are table tests.
- **Case 8: no TST-024 entry is left** in the allow-list (528 to 489 entries). The 18 `forcetypeassert` entries are fixed in code: caches and context values use the checked form, `validateToken` parses into its own claims map, and the five outbound clients share `security.NewTransport`, which no longer panics when a tracing library has replaced `http.DefaultTransport`. The one-off gosec findings carry `//nolint:gosec // <rule>: <reason>` on their line.
- Two gosec rules are scoped out as a whole, each with its reason in `.golangci.yml`: G120 (form without a body limit), because every plane caps the body at 1 MiB, now proven by `TestEveryPlaneCapsTheRequestBody`; and G706 (log injection), because logs are JSON.

**Tests:** semgrep 1.186.0 (the CI version), golangci-lint 2.11.4 (0 issues, no stale entry), unit, arch and the whole integration suite.
