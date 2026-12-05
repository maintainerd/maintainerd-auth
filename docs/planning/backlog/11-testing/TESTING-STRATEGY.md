# Testing strategy: maintainerd-auth (target architecture)

**Status legend:** `⬜ Todo` · `🟨 Partial` · `✅ Done`

**Principle.** Every security control needs at least one test that fails when the control is removed (a "guard test"). It also needs proof at the lowest tier where the risk actually lives:
- SQL predicates and single-use rows are proven against real Postgres.
- Browser and cookie behaviour is proven in a real browser.
- Spec compliance is proven by the OpenID Foundation suite.

Coverage % is a floor, not the goal. Mutation score on the security packages is the goal.

## 1. Test pyramid and tier contracts

| Tier | Purpose: what this tier must prove | Tooling | Runs in CI on | Gate | Status |
|---|---|---|---|---|---|
| Unit (beside source) | Every branch of every guard, with one negative sub-test per guard. Deterministic (injected clock and RNG). Asserts dependency side-effects (revocations, denylist writes), not just status codes. | `go test -race -shuffle=on`, testify, function-field mocks | every PR | per-package coverage floors (§4); `-race`; zero unconditional `t.Skip` | 🟨 (exists, 73.4 %; guard gaps in SECURITY-TEST-MATRIX) |
| Integration (`tests/integration`, tag `integration`) | Real Postgres 17 and Redis 7 with **real migrations**. Real repositories, real `buildPublicRouter` / `buildInternalRouter` over `httptest.Server`. Proves SQL tenant predicates, single-use under concurrency, cascades, cache TTL/invalidation, and full middleware chains with seeded users. | testcontainers-go (postgres, redis modules), `go test -tags integration -p 1` | every PR (≈5–8 min budget) | must pass; per-suite case checklist | ⬜ (current tier is sqlmock and stubs, 2/4 packages do not compile) |
| E2E API (`tests/e2e`, tag `e2e`) | The real server binary or Docker image, with real HTTP on ports 8080 and 8081. OIDC flows are driven by **real RP libraries** (go-oidc + x/oauth2; openid-client for Node) through discovery, never hand-built requests. Covers contract status, headers and body; tenant isolation; 401/403/429 matrices. | docker compose (`maintainerd-dev` `auth` profile or a slim `tests/e2e/compose.yml`), go-oidc, openid-client | merge to `main` / `develop` and nightly | must pass | ⬜ (current tier is stub handlers) |
| E2E browser | The hosted login, consent and MFA UIs plus the console. **A cross-site SPA on a different registrable domain** (the owner's main pain). Cookie and third-party-cookie behaviour per engine. | Playwright (Chromium, Firefox, WebKit), `--host-resolver-rules` or `/etc/hosts` in the CI container | merge to `main` and nightly | must pass on all 3 engines | ⬜ |
| Conformance | OIDC OP certification profiles. | OpenID Foundation conformance-suite (Docker) + plan configs in repo | nightly and pre-release | no FAILED/WARNING beyond an allow-list | ⬜ |
| Fuzz | Parsers and matchers never panic and keep their invariants. | native `go test -fuzz`; corpora in `testdata/fuzz` | seeds on every PR (automatic); 10 min/target nightly | crash = fail; new corpus committed | 🟨 (4 targets, none on security parsers) |
| Property | Evaluator and matcher algebra (deny dominance, monotonicity, wildcard soundness). | `pgregory.net/rapid` | every PR | must pass | ⬜ |
| Mutation | Tests actually catch guard removal. | `gremlins` (go-gremlins) per security package | nightly; weekly full | efficacy ≥ 85 % on security packages (ratchet) | ⬜ |
| Contract | core↔auth proto and SetupService behaviour; SDK↔server (Go and JS) token verification against a live issuer. | `buf breaking`, proto drift check, bufconn contract suite, SDK tests against the e2e env | every PR (proto); nightly (SDK) | must pass | 🟨 (`buf breaking` only, in auth) |
| Load / perf | p95 and error budgets for the token endpoint, JWKS, introspection, userinfo and PDP. | k6 (+ xk6-grpc or ghz for gRPC PDP) | nightly smoke; release full | p95/p99 thresholds | 🟨 (script exists, wrong endpoints, not in CI) |
| DAST | Running-system scanning of the public and internal APIs. | OWASP ZAP baseline + API scan (from `docs/openapi.yaml`) | nightly | no High alerts | ⬜ |
| SAST / SCA | Code and dependency scanning. | CodeQL (Go, JS), Semgrep, gosec, gitleaks, govulncheck (all present) + custom Semgrep rules | every PR | fail on High | ✅ (present) / 🟨 (no custom rules; golangci enables only govet and staticcheck) |
| Frontend unit | SPA OAuth state, PKCE and CSRF wiring; route guards. | Vitest + Testing Library + MSW | every PR | coverage thresholds in `vite.config.ts` | 🟨 (no thresholds, no MSW) |

## 2. Harnesses to build

| Harness | Design | Location (proposed) | Tickets | Status |
|---|---|---|---|---|
| **H1 Integration harness** | `TestMain` starts testcontainers Postgres and Redis once per package, runs the real migration registry (`internal/platform/runner/migration.go`), and builds `app.Application` with real repositories. Each test gets its own tenant (unique slug) for isolation and parallelism. Helpers: `SeedTenant`, `SeedUser(perms…)`, `SeedClient(type, uris…)`, `MintToken(user, client, acr)`, `NewPublicServer()` / `NewInternalServer()` (wraps `buildPublicRouter` / `buildInternalRouter` in `httptest.Server`). **Needs a small exported test seam in `internal/server`**, because today `buildPublicRouter` is unexported. | `tests/integration/harness/` | TST-011 | ⬜ Todo |
| **H2 Concurrency kit** | `RaceN(n, fn)` runs `n` goroutines through a barrier and returns the results. It asserts exactly one success for single-use resources. | `tests/integration/harness/race.go` | TST-012 | ⬜ Todo |
| **H3 E2E stack** | A compose file reusing `maintainerd-dev/docker-compose.yml` (`auth` profile: postgres, redis, rabbitmq, auth, nginx, console, identity). It adds an `rp-spa` service on a **different site** (`app.rp-example.test`) and a `mock-idp` (OIDC + SAML) container. A local CA is generated in CI (the `scripts/generate-local-certs.sh` pattern). The setup wizard is replaced by a headless bootstrap via gRPC `SetupService` or the REST wizard. | `tests/e2e/compose.yml`, `tests/e2e/bootstrap/` | TST-014, TST-015 | ⬜ Todo |
| **H4 RP drivers** | A Go RP (go-oidc + oauth2 + PKCE) and a Node RP (`openid-client`). Both are driven headless through the hosted login, using Playwright for the user interaction. | `tests/e2e/rp/` | TST-014 | ⬜ Todo |
| **H5 Playwright** | Projects for chromium, firefox and webkit. Fixtures: `loginAs(user)`, `withMFA(totp)`, `thirdPartyCookies: 'blocked'`. | `web/e2e/` (shared by console and identity) | TST-014, TST-015, TST-022 | ⬜ Todo |
| **H6 Mock upstream IdP** | An OIDC IdP with key rotation and a forged-token mode, plus a SAML IdP able to emit signed, unsigned, XSW-wrapped, replayed and expired assertions. | `tests/fixtures/idp/` (Go, reusing `crewjam/saml` + `goxmldsig`) | TST-003, TST-005 | ⬜ Todo |
| **H7 Resolver seam for SSRF** | One shared `safedial` package with an injectable `Resolver` interface, so the dial guards can be tested with a fake DNS (rebinding, multi-answer, IPv4-mapped IPv6). This replaces the 4 copies. | `internal/platform/safedial` (refactor) | TST-006 | ⬜ Todo |
| **H8 Conformance runner** | Brings up the conformance-suite container plus H3. Plan JSONs are committed. A script exports results as JUnit. | `tests/conformance/` | TST-016 | ⬜ Todo |
| **H9 Fake clock** | `platform/clock` interface injected into jwt, oauth, mfa and authn, so leeway, TTL and step-up freshness boundaries are deterministic. | `internal/platform/clock` | TST-007, TST-027 | ⬜ Todo |

## 3. CI pipeline stages

| Stage | Trigger | Jobs | Time budget | Blocking | Status |
|---|---|---|---|---|---|
| S0 Static | PR | buf lint/breaking, golangci-lint (+gosec, errcheck, bodyclose, noctx), staticcheck, Semgrep (+custom rules), gitleaks, govulncheck, CodeQL | ≤ 6 min | yes | 🟨 (present except custom rules and extra linters) |
| S1 Unit | PR | `go test -race -shuffle=on -coverprofile` with per-package gate (`go-test-coverage`); fuzz seed corpora run automatically; rapid properties; Vitest with thresholds (console, identity, JS SDK); Go SDK tests | ≤ 8 min | yes | 🟨 (race and coverage present; no per-package gate, no SDK in CI) |
| S2 Integration | PR | `go test -tags integration ./tests/integration/...` with testcontainers | ≤ 10 min | yes | ⬜ |
| S3 Contract | PR (proto paths), nightly | proto drift check core↔auth; SetupService contract suite; SDK-vs-live-issuer suite | ≤ 5 min | yes | ⬜ |
| S4 E2E | push to main/develop, nightly | compose up → API e2e (Go and Node RPs) → Playwright (3 engines) including the cross-site SPA | ≤ 20 min | yes on main | ⬜ |
| S5 Deep security | nightly | conformance suite; fuzz 10 min/target; gremlins mutation on security packages; ZAP baseline + API scan | ≤ 90 min | opens an issue on regression | ⬜ |
| S6 Perf | nightly smoke; release | k6 token/JWKS/introspect/userinfo + PDP gRPC | smoke 5 min | release-blocking | ⬜ |

## 4. Coverage gates

Use `vladopajic/go-test-coverage` (`.testcoverage.yml`) for per-package floors. Start each floor at the current value and ratchet upward; never let it drop.

| Scope | Packages | Floor now → target | Notes | Status |
|---|---|---|---|---|
| Security-critical | `platform/jwt`, `platform/middleware`, `platform/dpop`, `platform/crypto`, `platform/mrn`, `platform/signedurl`, `platform/cookie`, `platform/security`, `oauth`, `authn`, `mfa`, `idp`, `federation`, `iam`, `client`, `webhook` | current → **95 %** + mutation efficacy ≥ 85 % | `federation` 39.2 %, `mfa` 70.5 %, `webhook` 70.3 %, `idp` 74.7 %, `oauth` 77.1 % are furthest away | ⬜ Todo |
| Security wiring | `internal/server` (router, `grpc_permissions.go`, interceptors), `internal/app` adapters with logic (`adapters_oauth_client_perms.go`) | **remove from Codecov `ignore`**; 90 % | Today `codecov.yml` ignores `internal/server` and `internal/app`, so the router authz wiring is not measured | ⬜ Todo |
| Domain | `tenant`, `user`, `secpolicy`, `branding`, `notifier`, `authevent`, `invite`, `auditlog`, `event`, `setup`, `shared`, `dashboard` | current → 85 % | `event` 7.5 %, `auditlog` 33.8 %, `invite` 42.5 % | ⬜ Todo |
| Total | `./...` excluding gen | 68 % → 80 % | Fix the docs contradiction: `testing.md:46` says "≥80% per domain package is the CI floor", `testing.md:1046` says "no hard percentage gate", and CI enforces 68 % total | ⬜ Todo |
| Frontend | web/console, web/identity | none → lines 70 % / branches 60 %, with 90 % on `src/utils/oauth*`, `services/api/client.ts` | Add `coverage.thresholds` in `vite.config.ts`; upload to Codecov (not done today) | ⬜ Todo |
| JS SDK | maintainerd-sdk-javascript | enforce the existing 100/75 | `test:cov` never runs in CI | ⬜ Todo |

## 5. Fuzz and property targets

| Target | Function | Invariant | Ticket | Status |
|---|---|---|---|---|
| FuzzMRNParse | `platform/mrn.Parse`, `ParsePattern`, `MatchPattern` | no panic; `Parse(String(x)) == x`; a pattern never matches across a `:` segment | TST-019 | ⬜ Todo |
| FuzzRedirectMatch | `client.MatchClientRedirectURI`, `ValidateRegisteredRedirectURI` | a match implies byte-equality or an RFC 8252 loopback-only port difference; never matches a different host | TST-019 | ⬜ Todo |
| FuzzJWTValidate | `jwt.ValidateTokenWithContext` / access variant | never accepts a token not signed by the store key; no panic on any header/claims JSON | TST-019 | ⬜ Todo |
| FuzzSAMLResponse | `HandleSAMLResponse` via crafted XML (with H6) | never yields an assertion without a valid signature over the consumed element | TST-003 | ⬜ Todo |
| FuzzScopeParse | `oauth.parseScopes`, `validateClientAllowedScopes` | the result is a subset of the client's allowed scopes; no empty or duplicate scope | TST-019 | ⬜ Todo |
| FuzzWildcardMatch | `iam.wildcardMatch` | agrees with a reference glob-to-regexp oracle | TST-018 | ⬜ Todo |
| FuzzCORSOrigin | `client.normalizeOrigin` (`cors_origins.go:189`) | idempotent; never normalises two different sites to one origin | TST-019 | ⬜ Todo |
| FuzzDPoPProof | `dpop.ValidateProof` | no panic; rejects any proof where `htm`/`htu`/`iat`/`jti` is not bound | TST-019 | ⬜ Todo |
| FuzzResolveTenantHost | `shared.ResolveTenantHost` | exists | — | ✅ Done |
| Property: deny dominance | `iam.Evaluate` | for any docs D and any matching deny S, `Evaluate(D ∪ S)` is not allowed | TST-018 | ⬜ Todo |
| Property: allow monotonicity | `iam.Evaluate` | removing an allow statement never turns a deny into an allow | TST-018 | ⬜ Todo |
| Property: statement order | `iam.Evaluate` | the result is invariant to doc and statement permutation | TST-018 | ⬜ Todo |

## 6. Prioritized roadmap

| Phase | Deliverable | Tickets | Exit criterion | Status |
|---|---|---|---|---|
| **P0: Stop the false signal (week 1)** | Quarantine or delete the stub-handler `tests/e2e` and sqlmock "integration" tests, or rename them as unit tests. Fix the 2 non-compiling packages. Add `docs/planning/test-coverage.md` (referenced by `CLAUDE.md:69` and `testing.md`, but missing). Add a per-package coverage gate at current values. | TST-023, TST-027 | CI is honest: nothing claims integration or e2e coverage it does not have | ⬜ Todo |
| **P1: Guard tests for uncaught controls (weeks 1–3)** | Unit tests for the 15 uncaught guards plus the 0 % security functions. | TST-001 → TST-010 | every row in the guard mutation table is ✅ | ⬜ Todo |
| **P2: Real integration tier (weeks 3–5)** | H1 and H2 harness; single-use and concurrency suite; tenant isolation matrix; escalation SQL; secrets-at-rest and log capture. | TST-011, TST-012, TST-013, TST-018, TST-025 | the integration stage is green in CI on every PR | ⬜ Todo |
| **P3: Real E2E + cross-site SPA (weeks 5–8)** | H3, H4 and H5; OIDC flows through real RPs; Playwright on 3 engines; cross-site SPA; session lifecycle. | TST-014, TST-015, TST-017, TST-022 | the owner's cross-domain scenario is green on Chromium, Firefox and WebKit | ⬜ Todo |
| **P4: Certification-grade (weeks 8–10)** | OpenID conformance (Basic, Config, Dynamic, RP-initiated logout, back-channel logout); fuzz and property suite; mutation testing nightly. | TST-016, TST-019, TST-020 | conformance plans pass; mutation efficacy ≥ 85 % on security packages | ⬜ Todo |
| **P5: Ecosystem and ops (weeks 10–12)** | core↔auth and SDK contract tests; ZAP; SAST rules; k6 suite. | TST-021, TST-024, TST-026 | nightly S3/S5/S6 green | ⬜ Todo |

### What to build first, and why

1. **TST-001, TST-002, TST-008.** These are small unit-test PRs, each under a day. They close guards whose removal would ship silently today: lockout, refresh-reuse family revocation, PKCE downgrade, and the first-party boundary.
2. **TST-003, TST-004.** SAML ACS and token federation are unauthenticated parse-and-trust paths at 0 % coverage. They are the highest blast radius.
3. **TST-011 (harness).** Every High ticket depends on it. Without real Postgres, no tenant-isolation or single-use claim is proven.
4. **TST-015 (cross-site SPA).** This is the owner's stated pain, and today no test of any kind exercises a browser on a different site.
