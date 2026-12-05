# TST-011: The integration tier is not real (sqlmock and miniredis, 2/4 packages do not compile, never run in CI); build a testcontainers harness

| Field | Value |
|---|---|
| Status | ✅ Done |
| Type | Test harness · CI gate |
| Severity | High |
| Tier | Integration |
| Component | `tests/integration/**`, `internal/platform/runner` (migrations), `internal/app`, `internal/server` (router builders), `.github/workflows/ci.yml` |

## Summary
`docs/contributing/testing.md` §"Integration test standards" demands a real Postgres with the live migration schema, real Redis, real repository constructors, and "never sqlmock or fake structs".

The current `tests/integration` tree does the opposite:
- Every repository test is `go-sqlmock` with regex SQL.
- Two files never call package code at all.
- The cache suite uses miniredis and does not compile.
- The middleware "chain" uses stub handlers with no positive path.
- Nothing runs in CI.

As a result there is **zero automated evidence** that:
- a single migration applies to Postgres;
- any tenant predicate is correct;
- any single-use UPDATE is atomic;
- any cascade or unique constraint behaves as the services assume.

## Current state
- `go test -tags integration -exec /bin/true ./tests/integration/...` fails to build `cache` (`undefined: cache.UserContext`, `cache.AuthProvider`, `cache.AuthClient`) and `repository` (`unknown field Identifier`, `IsPublic` in `tenant.TenantRepositoryGetFilter`).
- `repository/oauth_test.go:15-82` and `repository/user_test.go`: local structs (`testOAuthToken`, `testUser`) driven through raw GORM. They test GORM, not maintainerd.
- `tenant_isolation_test.go:35-92` checks that 3 finders' SQL **contains** `tenant_id` (regex). It cannot detect a wrong value, an `OR`, or a missing predicate on joins.
- `middleware/auth_chain_test.go:151-170`: the test named "without X-Session-ID passes through" asserts 401. `go vet` flags 11× "using resp before checking for errors".
- `ci.yml` "Run tests" runs `go test ./...` with no tags. The `Makefile` has no integration target.
- `runner/migcheck_fresh_test.go:55` (unit tree) can apply migrations to a real DB but skips unless `MIGCHECK_DSN` is set, and CI never sets it.

## Test cases
| # | Case (given / when / then) | Asserts | Status |
|---|---|---|---|
| 1 | Fresh Postgres 17 container → run the migration registry | all migrations apply; re-running is a no-op; schema matches the GORM models (no missing columns or indexes: compare `information_schema` to model tags) | ⬜ Todo |
| 2 | Setup bootstrap via the real `SetupService` (tenant + admin + system clients) | rows exist; the setup lock is set; a second bootstrap is refused | ⬜ Todo |
| 3 | Per-test tenant factory (`SeedTenant`) with a unique slug | tests can run with `t.Parallel()` without interference | ⬜ Todo |
| 4 | `NewPublicServer()` / `NewInternalServer()` wrap the real `buildPublicRouter` / `buildInternalRouter` in `httptest.Server` with a real `Application` | `GET /health` 200; `GET /.well-known/openid-configuration` issuer equals the configured `APP_PUBLIC_HOSTNAME` | ⬜ Todo |
| 5 | Positive middleware chain: seeded user with permission `X`, JWT minted by `MintToken` | protected route → 200 with the expected body | ⬜ Todo |
| 6 | Negative chain: no JWT / expired / wrong signature / ID token / revoked session / denylisted JTI / missing permission | 401/401/401/401/401/401/403 | ⬜ Todo |
| 7 | Cache: user-context round-trip in real Redis; TTL expiry; invalidation on role change evicts only that user's keys; tenant-namespaced keys | asserted against real Redis 7 | ⬜ Todo |
| 8 | Delete or replace all sqlmock-based files under `tests/integration/` | they move into unit tests (if useful) or are deleted | ⬜ Todo |
| 9 | Fix both compile failures (or delete those suites) | `go vet -tags integration ./tests/...` is clean | ⬜ Todo |
| 10 | CI job `integration` on every PR (`go test -tags integration -p 1 -race ./tests/integration/...`), using the GitHub Actions Docker service or testcontainers | runs in ≤ 10 min; blocking | ⬜ Todo |

## Harness / tooling needed
- `github.com/testcontainers/testcontainers-go` with the `postgres` and `redis` modules. Use reuse mode for local development.
- `tests/integration/harness`: `TestMain` that boots the containers, runs migrations, builds the `Application`; plus `SeedTenant`, `SeedUser`, `SeedClient`, `MintToken`, `NewPublicServer`, `NewInternalServer`.
- **Code seam needed** (owner decision): an exported test constructor in `internal/server` (for example `server.NewTestRouters(app)`), because `buildPublicRouter` is unexported today. Alternatively, put the harness in `package server` under `_test.go` with the `integration` tag.
- A `make test-integration` target.

## Done when
- [ ] `tests/integration` contains no `go-sqlmock` or `miniredis` imports
- [ ] The CI `integration` job is green and required on PRs
- [ ] The harness is used by TST-012, TST-013, TST-017, TST-018 and TST-025

## Related
COVERAGE-MATRIX "What the integration and e2e tiers actually are"; TST-012, TST-013, TST-023.

## Fix 2026-11-28
Left Todo: not contained. It needs a new dependency (`testcontainers-go` plus its postgres/redis modules, a `go.mod`/`go.sum` change), Docker on the runner, and the owner decision on the router seam (`server.NewTestRouters` vs. a `package server` integration file). None of that fits a tests-only, low-RAM batch, and CI wiring cannot be verified locally.

Plan:
1. Owner picks the seam. Then add `tests/integration/harness` with `TestMain` that boots Postgres 17 and Redis 7 (testcontainers reuse mode), runs `runner` migrations, and builds `Application`.
2. Add helpers `SeedTenant`, `SeedUser`, `SeedClient`, `MintToken`, `NewPublicServer`.
3. Delete the sqlmock/miniredis suites and the two non-compiling packages (cases 8–9).
4. First real tests: cases 1, 4, 5, 6.
5. Add a CI `integration` job (`go test -tags integration -p 1 ./tests/integration/...`, Docker service) and make it required (TST-023).

## Fix 2026-11-28
Built the real integration harness. Tests and test infrastructure only; one build-tagged seam in `internal/server`.

- `tests/integration/harness` (tag `integration`): testcontainers-go v0.42.0 (`postgres`, `redis` modules; test-only dependency, no other module was upgraded). `Boot` starts Postgres 17 and Redis 7, sets the env and runs `config.Init` like `cmd/server` (APP_ENV=development, a generated RSA key, `APP_PUBLIC_HOSTNAME` = the public httptest URL, so it is the only accepted issuer), then `jwt.InitJWTKeys`, `config.InitDB`, `RunMigrations`, `app.NewApp`, `oauth.InitSigningKeys` and the same combined JTI checker. The real routers are served in `httptest` servers. `StartRedis` is for cache-only suites. Helpers: `env.Bootstrap` (real `SetupService.CreateTenant` + `CreateAdmin`, once), `env.Login` (public `/api/v1/login`), `harness.StepUp` (re-mints a session as acr=2 with `AuthTime: time.Now()` for `RequireStepUp` routes), `harness.Do`.
- Router seam (the owner decision in this ticket): `internal/server/routers_integration.go`, `//go:build integration`, `server.NewTestRouters(app)` returns the real `buildInternalRouter` / `buildPublicRouter`. Production builds never compile it.
- Tests (`tests/integration`):
  - `TestHarness_MigrationsAreIdempotent` (case 1, re-run is a no-op), `TestHarness_PublicRouterServesHealthAndDiscovery` (case 4, issuer = `APP_PUBLIC_HOSTNAME`), `TestHarness_SetupBootstrapIsOneShot` (case 2).
  - `TestExternalClientRoundTrip`: console-created SPA (`POST /api/v1/clients` + `/uris`) → `/oauth/authorize` with PKCE on the hosted-login session → consent → `/oauth/token` → `/oauth/userinfo` 200 with the token's `sub` → refresh rotates and the new token is accepted → replaying the code is `invalid_grant` and the first access token is then 401 (RFC 6749 §4.1.2).
  - `TestAuthChain_ProtectedManagementRoute` (cases 5–6): `GET /api/v1/clients` on the real internal router: seeded admin 200; no token, garbage, other-key signature, denylisted JTI, unknown subject: 401.
  - `repository/`: `TestTenantFK_CrossTenantReferencesRejected` (raw rows and `ClientRepository.Create` with another tenant's service → FK violation), `TestTenantScopedFinders_DoNotCrossTenants`, `TestAuthCodeMarkUsed_ExactlyOneConcurrentWinner`, `TestLockoutRecordFailure_ConcurrentAttemptsLockOnce`.
  - `cache/` now runs on real Redis (case 7).
- Cases 8–9: the sqlmock suites (`tenant_isolation_test.go`, `repository/{client,iam,oauth,tenant,user}_test.go`) and the stub `middleware/auth_chain_test.go` are deleted; `cache` and `repository` compile; `go vet -tags integration,e2e ./tests/...` is clean.
- Case 10: CI job `integration` (no-sqlmock/miniredis grep guard, vet of tagged tiers, `make test-integration` = `go test -tags integration -p 1 -count=1 -race ./tests/integration/...`). Run locally with Docker: all three packages pass (root ~7 s, repository ~5 s, cache ~24 s incl. container start).
- Mutation check: removing `AND used = false` from `MarkUsed` (overlay) fails `TestAuthCodeMarkUsed_ExactlyOneConcurrentWinner` (20 winners).

**Real bug found (not fixed): RFC 7591 registration 500s on Postgres.** `POST /api/v1/oauth/register` inserts `oauth.Client` (`internal/oauth/deps.go:90-111`), which has no `default:true` on `RequirePKCE` and no `BeforeCreate` for `ClientUUID`. Postgres rejects the INSERT: `null value in column "require_pkce" … violates not-null constraint (23502)`, and `client_uuid` would be the nil UUID (second registration collides on UNIQUE). sqlmock never saw it. Pinned by `TestDynamicClientRegistration_PersistsOnPostgres` (skipped with a BUG note; remove the Skip after the fix). Fix: set `ClientUUID: uuid.New()` and `RequirePKCE: ptr.Ptr(true)` (or the gorm default tag) in `service_register.go`, or create through the client package model.

Left open: case 1 schema-vs-model comparison (`information_schema` vs GORM tags), case 3 per-test tenant factory over the API (repository tests seed with SQL), the rest of case 6 (expired token, ID token as bearer, revoked session, 403 missing permission), making the CI job required (repository ruleset, owner), and use by TST-017/018/025. The SPA in the round trip is created through the console API because DCR is broken (above).

## Fix 2026-11-28 (sweep 3)
- The harness and the router seam build under `integration || e2e`, so tests/e2e runs on the same real stack.
- `harness.Login` clears the per-IP login counters before signing in (every integration test logs in from 127.0.0.1; ten logins a minute would throttle the package). The throttle itself is tested in e2e with a distinct client IP per test.
- New uses of the harness: TST-017 (`TestSessionRevocation_AdminSuspendsUser`, `TestJTIDenylist_TTLMatchesTokenLifetime`), TST-018 (`TestGrantAuthority_ActorAndRolePermissions`), TST-025 (`TestAtRest_SecretsAreEncryptedInTheirRows`, `TestLogs_NoCredentialsInTheLogStream`).
- Making the job required: `ci.yml` now has a `CI gate` job that needs every PR job including `integration`; requiring that one check in the ruleset makes the integration job required (see TST-023).

Left open: case 1 schema-vs-model comparison, case 3 per-test tenant factory over the API, the rest of case 6 (expired token, ID token as bearer, 403 missing permission at router level).

## Fix 2026-12-03
- Case 1: the schema-vs-model check already exists (`TestProjectionsMatchSchema`, `TestProjectionNullabilityMatchesSchema` and `TestMigrationsApplyToFreshDatabase` in `internal/platform/runner`), but it skips without `MIGCHECK_DSN` and no job set it, so it never ran in CI. `ci.yml` `integration` now runs those packages (plus the tenant and audit retention real-DB tests) against an empty `postgres:17-alpine` service and fails if any of them still skips. Verified locally against a fresh postgres:17-alpine container: all pass, none skip.
- Case 3: per-test tenants exist on both tiers — `regularTenant` (`tests/integration/tenant_suspension_test.go`, a real tenant + owner through `POST /tenants`) and `seedTenant` (`tests/integration/repository`, unique rows per test); the new isolation matrix and lockout tests use them.
- Case 6: `TestAuthChain_ProtectedManagementRoute` (real internal router, `GET /api/v1/clients`) adds: an expired token (the session re-signed with the deployment key; the unchanged re-signed copy is accepted as a baseline), an ID token as bearer and a revoked session → 401; a signed-in user without `client:read` → 403. With the earlier no-token, garbage, foreign-key, denylisted-jti and unknown-subject cases, case 6 is complete.

**Owner action:** require the single check "CI gate" on `main`/`develop` in the repository ruleset (it needs `integration` and `e2e`), as described under TST-023.
