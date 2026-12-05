# Coverage matrix: maintainerd-auth (area 11, testing)

**Status legend:** `⬜ Todo` · `🟨 Partial` · `✅ Done`
**Depth legend:** ✅ Deep (negative and abuse cases; a guard deletion would be caught) · 🟨 Shallow or partial · ⬜ Missing

## How this was measured

| Item | Value |
|---|---|
| Date | 2026-10-15 04:46 UTC |
| Repo / commit | `maintainerd-auth` @ `17aecdbc`, plus 28 uncommitted working-tree files (`git status --short`, mostly `internal/iam`, `internal/oauth`, `internal/setup`, `web/`). The numbers reflect that working tree. |
| Toolchain | `go version go1.26.6 linux/amd64` |
| Command (per package) | `cd maintainerd-auth && go test -count=1 -cover ./internal/...` (unit tier only, no build tags). Wall time 58 s. All 48 packages with tests passed; none needed a database. |
| Command (total) | `go test -count=1 -coverprofile=/tmp/tst11_cover.out ./internal/...`, then `grep -v internal/platform/gen/` and `go tool cover -func` |
| **Total, generated code excluded** | **73.4 %** (`internal/...` only. CI measures `./...`, which also includes `cmd/`. The CI floor is 68 %, `ci.yml` "Enforce coverage floor".) |
| Total, generated code included | 56.9 % |
| Integration tier compile check | `go test -tags integration -exec /bin/true ./tests/integration/...` (builds the binaries but runs nothing): **2 of 4 packages FAIL to build**. `cache`: `undefined: cache.UserContext / cache.AuthProvider / cache.AuthClient`. `repository`: `unknown field Identifier / IsPublic in tenant.TenantRepositoryGetFilter`. |
| E2E tier compile check | `go test -tags e2e -exec /bin/true ./tests/e2e/...`: builds. `go vet` reports 6× "using resp before checking for errors". |
| Do integration/e2e run in CI? | **No.** `ci.yml` runs `go test ./...` with no `-tags`. `Makefile` targets `test` / `test-race` / `test-cover` also pass no tags. |

### What the "integration" and "e2e" tiers actually are

| Tier | Files | Reality | Evidence |
|---|---|---|---|
| `tests/integration/` (13 files, 46 tests) | `repository/*`, `tenant_isolation_test.go` | **No real Postgres anywhere.** Everything goes through `go-sqlmock` with regex SQL matching. `repository/oauth_test.go` and `user_test.go` define local test structs (`testOAuthToken`, `testUser`) and call raw GORM, so they **never execute package code**. | `repository/oauth_test.go:15-26,28-42` |
| | `cache/*` | `miniredis`, not real Redis. **The package does not compile.** | compile check above |
| | `middleware/auth_chain_test.go` | Stub handlers on a chi router. There is no positive path with a valid token or seeded user. The test named "without X-Session-ID passes through" asserts 401. | `auth_chain_test.go:151-170` |
| | `oauth_pkce_test.go` | Calls three pure crypto functions. No DB and no endpoint. | `oauth_pkce_test.go:21-54` |
| `tests/e2e/` (14 files, 13 tests) | all | **Every test builds a stub `chi.Router` with inline handlers that return hard-coded JSON, then asserts that same JSON** (it tests the mock). No real router, no server binary, no DB. This directly violates `docs/contributing/testing.md` §"E2E test standards" ("never inline stub handlers"). | `oauth_flow_test.go:15-63` (stub `/token` returns `"e2e-oauth-at"`, asserted at :86), `auth_test.go:24-53`, `multi_tenant_test.go:16-43` |

### Unit-tier hygiene numbers

| Signal | Count | Evidence |
|---|---|---|
| Test files / `func Test` | 544 / 3,076 | `find internal cmd -name '*_test.go'` |
| Native fuzz targets | 4 | `FuzzRPIDFromHostname` (mfa), `FuzzValidators` (valid), `FuzzLogSafe` (authn), `FuzzResolveTenantHost` (shared) |
| Property-based libs (rapid/gopter/quick) | 0 | grep on `go.mod` and tests |
| Benchmarks | 0 | — |
| `t.Skip` | 5 (1 unconditional) | `authn/service_email_verification_test.go:499` skips permanently: "crypto/rand.Reader replacement causes panic" |
| `time.Now()` in tests / injected clocks in src | 565 / 0 | Tests are wall-clock dependent |
| Files using `go-sqlmock` | 99 | Repository "tests" assert SQL text, not behaviour |
| `t.Parallel()` | 20 | — |

## Per-package matrix

Targets are ≥95 % for security-critical packages and ≥80–85 % for domain packages. "n/a" means infrastructure that the integration tier should cover (the same exclusions as `codecov.yml`). "Integration" and "E2E" refer to the build-tagged tiers described above.

| Package | Unit cov % (stmts) | Has integration tests | Has e2e | Depth | Notes | Target % | Status |
|---|---|---|---|---|---|---|---|
| internal/platform/jwt | 87.0 (517) | ⬜ | ⬜ | 🟨 | alg allow-list (HS256/RS384), unknown `kid` and each required claim are tested (`jwt_test.go:441-631`). **No expired / nbf / leeway test anywhere**; PS384 is never presented; `ParseTokenUnverified`, `GenerateLogoutToken` and `InstallKeyFromPrivatePEM` are 0 %. The issuer allow-list lives in a permission-blocked file and is not assessed. | 95 | 🟨 |
| internal/platform/middleware | 77.9 (997) | 🟨 stub chain, not in CI | ⬜ | 🟨 | CSRF, CORS (registered origin, never credentialed), DPoP binding, first-party and management gates are deep. **`MultiIssuerAuthMiddleware` is 0 % although it is mounted on the whole public router** (`router.go:215`). `TenantIPRestrictionMiddleware` is 0 %. The `RequireStepUp` freshness branch (`jwt_middleware.go:257`) is untested. | 95 | 🟨 |
| internal/platform/dpop | 96.8 (247) | ⬜ | ⬜ | ✅ | Proof validation, nonce, `htu`/`ath`. `nonce_test.go` uses `time.Sleep`. | 95 | ✅ |
| internal/platform/crypto | 91.0 (134) | 🟨 pure fn | ⬜ | ✅ | PKCE S256, length and charset; encryption round-trip. | 95 | 🟨 |
| internal/platform/mrn | 97.6 (85) | ⬜ | ⬜ | ✅ | Table tests. **No fuzz target** on a parser that feeds the PDP. | 95 + fuzz | 🟨 |
| internal/platform/signedurl | 96.7 (92) | ⬜ | ⬜ | ✅ | Expired, tampered signature and tampered param are tested. | 95 | ✅ |
| internal/platform/cookie | 85.8 (113) | ⬜ | ⬜ | ✅ | Secure, SameSite and `__Host-` prefix forcing. | 95 | 🟨 |
| internal/platform/security | 65.2 (819) | ⬜ | ⬜ | 🟨 | Password policy and blocklist are deep; much of rate-limit and lockout helper code is untested. | 95 | 🟨 |
| internal/platform/cache | 84.7 (98) | 🟨 miniredis, **does not compile** | ⬜ | 🟨 | Holds the JTI denylist and user-context cache. | 90 | 🟨 |
| internal/platform/logging | 77.1 (83) | ⬜ | ⬜ | 🟨 | `TestPIIRedactHandler_NeutralizesInjection`. | 90 | 🟨 |
| internal/platform/config | 86.5 (503) | ⬜ | ⬜ | 🟨 | Secret managers (Vault, GCP, AWS) mocked. Not deep-sampled. | 80 | ✅ |
| internal/platform/apperror | 92.4 (105) | ⬜ | ⬜ | ✅ | — | 80 | ✅ |
| internal/platform/response | 87.0 (54) | ⬜ | ⬜ | ✅ | — | 80 | ✅ |
| internal/platform/pagination · jsonutil · ptr · valid | 90.9 · 100 · 100 · 100 | ⬜ | ⬜ | ✅ | `valid` has `FuzzValidators`. | 80 | ✅ |
| internal/platform/telemetry | 52.7 (93) | ⬜ | ⬜ | 🟨 | — | 70 | ⬜ |
| internal/platform/email | 27.6 (105) | ⬜ | ⬜ | ⬜ | SMTP sender. | 80 | ⬜ |
| internal/platform/sms | 45.1 (122) | ⬜ | ⬜ | ⬜ | — | 80 | ⬜ |
| internal/platform/geoip | 39.1 (23) | ⬜ | ⬜ | ⬜ | Feeds risk-based step-up. | 80 | ⬜ |
| internal/platform/retry | 0.0 (13) | ⬜ | ⬜ | ⬜ | No test files. | 80 | ⬜ |
| internal/platform/runner | 62.0 (71) | ⬜ | ⬜ | 🟨 | Codecov-ignored. `migcheck_fresh_test.go:55` skips without `MIGCHECK_DSN`. | n/a (integration) | ⬜ |
| internal/platform/database · /migration · model · gen | 0.0 · 3.1 · — · 0.0 | ⬜ | ⬜ | ⬜ | Codecov-ignored. Migrations are never applied to a real DB in any automated test. | n/a (integration) | ⬜ |
| internal/oauth | 77.1 (4028) | ⬜ (`repository/oauth_test.go` never calls oauth code) | ⬜ | 🟨 | Authorize/token checks are broad, but **the replay side-effects are not asserted** (TST-002). Repository single-use methods are 0 %: `authorize_request.Consume`, `device_code.ConsumeApproved`, `ciba.ConsumeApproved`, `dpop_nonce.ConsumeNonce`. `service_backchannel_logout` delivery is 0 %. Signing-key `Rotate`/`MarkCompromised` handlers and `startup_signing_key` are 0 %. | 95 | 🟨 |
| internal/authn | 83.4 (3016) | ⬜ | ⬜ | 🟨 | **The lockout gate is never exercised** (TST-001). The reset-password tenant binding is untested (TST-010). The magic-link test **pins an enumeration oracle** (`handler_magic_link_test.go:137-147`). `repository_user_lockout` and `repository_user_session` are 0 %. | 95 | 🟨 |
| internal/mfa | 70.5 (1585) | ⬜ | ⬜ | 🟨 | TOTP replay is unit-tested (`service_mfa_test.go:593`). **These are 0 %:** `VerifySMS`, `VerifyEmailOTP`, `VerifyFactor`, `SelfResetMFA`, `AdminResetMFAMethod`, `SendStepUpSMS`/`EmailOTP`, `webauthn_challenge.Consume` (TST-009). | 95 | 🟨 |
| internal/idp | 74.7 (3423) | ⬜ | ⬜ | 🟨 | SAML SLO signatures and RelayState replay are deep (`saml_slo_test.go`, `service_saml_test.go:163`). **These are 0 %:** `HandleSAMLResponse` (ACS), `ExchangeSAMLCode`, `exchangeUpstreamCode`, `ResolveBrokerUser`, `ResolveFederatedPrincipal`, `validateAudience`, `resolveAndValidate` (SSRF dial). | 95 | 🟨 |
| internal/federation | 39.2 (785) | ⬜ | ⬜ | ⬜ | Claim-mapping and subject-pattern helpers are deep (`security_workload_exchange_test.go`). **`ExchangeWorkloadToken` is 0 %** (an unauthenticated token-for-token exchange), as are `federationResolveAndValidate` (SSRF), the gRPC handler, and the service CRUD. | 95 | ⬜ |
| internal/iam | 95.4 (3541) | 🟨 sqlmock (`tenant_isolation_test.go`) | ⬜ | ✅ | Evaluator tables cover deny-wins, fail-closed version/effect and the MRN type wall (`policy_evaluator_test.go`). Step-up route gates are positive and negative (`routes_stepup_test.go:126`). No property tests. | 95 | ✅ |
| internal/client | 85.5 (2922) | 🟨 sqlmock | ⬜ | 🟨 | Redirect matcher is deep (`redirect_match_test.go:19-100`), as is the CORS origin resolver. `handler_client_role.AssignRole`/`RemoveRole` and the `repository_grant_authority` SQL (escalation guard input) are 0 %. | 95 | 🟨 |
| internal/webhook | 70.3 (634) | ⬜ | ⬜ | 🟨 | URL and IP denylist tables are good (`security_url_test.go:74`). **The pinned-dial SSRF guard is 0 %** (`deliver_client.go:44`). Zero cross-tenant tests. | 95 | 🟨 |
| internal/server | 68.4 (870) | ⬜ | ⬜ | 🟨 | gRPC is deep: default-deny, on-behalf-of, cert binding, control-policy coverage, contract fully served. The public first-party boundary test is only a proxy (TST-008). **Codecov ignores this package**, so the router security wiring is not measured. | 90 | 🟨 |
| internal/server/grpctest | 100 (32) | — | — | ✅ | bufconn harness. | 90 | ✅ |
| internal/setup | 57.5 (795) | ⬜ | ⬜ | 🟨 | The one-time lock is unit-tested (`service_setup_test.go:54,98,616`; `service_setup_lock_test.go`). The REST wizard is refused when orchestrated (`handler_setup_bootstrap_test.go:29`). No concurrent-setup race test. | 90 | 🟨 |
| internal/secpolicy | 85.5 (1123) | ⬜ | ⬜ | 🟨 | Not deep-sampled. | 85 | ✅ |
| internal/tenant | 85.1 (1850) | 🟨 sqlmock, **does not compile** | ⬜ | 🟨 | Member mutations require step-up (`routes_test.go:92`). | 85 | ✅ |
| internal/user | 78.2 (4300) | ⬜ (`repository/user_test.go` never calls user code) | ⬜ | 🟨 | Step-up route check (`routes_test.go:107`). Not deep-sampled. | 85 | 🟨 |
| internal/shared | 82.4 (131) | ⬜ | ⬜ | ✅ | `FuzzResolveTenantHost`. | 90 | 🟨 |
| internal/branding | 77.4 (1063) | ⬜ | ⬜ | 🟨 | 1 isolation mention. | 80 | 🟨 |
| internal/notifier | 79.3 (275) | ⬜ | ⬜ | 🟨 | Stores SMTP/SMS credentials. 0 isolation tests. | 85 | 🟨 |
| internal/authevent | 73.1 (450) | ⬜ | ⬜ | 🟨 | 0 isolation tests. | 80 | 🟨 |
| internal/invite | 42.5 (412) | ⬜ | ⬜ | ⬜ | The handler only tests `Send`, which is status-only and whose mock ignores `tenantID` (`handler_invite_test.go:63-76`). Resend/List/Revoke handlers are untested. 0 isolation tests. | 85 | ⬜ |
| internal/auditlog | 33.8 (139) | ⬜ | ⬜ | ⬜ | SOC2 audit log. Service untested. | 80 | ⬜ |
| internal/dashboard | 20.0 (55) | ⬜ | ⬜ | 🟨 | Only a route-permission test. | 80 | ⬜ |
| internal/event | 7.5 (784) | ⬜ | ⬜ | ⬜ | Outbox relay and AMQP publisher. `amqp_redact_test.go` exists. | 80 | ⬜ |
| internal/webui | 90.2 (41) | ⬜ | ⬜ | ✅ | — | 80 | ✅ |
| internal/app | 17.7 (1292) | ⬜ | ⬜ | ⬜ | DI root, Codecov-ignored. The adapters contain security logic (e.g. `adapters_oauth_client_perms.go`). | n/a (e2e) | ⬜ |
| internal/setup/seeder | 15.2 (488) | ⬜ | ⬜ | ⬜ | Codecov-ignored. Seeds the default control policy. | n/a (integration) | ⬜ |
| internal/authctx · platform/templates/emailtemplate | no tests | — | — | — | — | — | — |

## Lowest packages (excluding Codecov-ignored infrastructure)

| Rank | Package | Cov % | Why it matters |
|---|---|---|---|
| 1 | internal/event | 7.5 | Outbox and webhook fan-out |
| 2 | internal/dashboard | 20.0 | — |
| 3 | internal/platform/email | 27.6 | Delivers reset and magic-link tokens |
| 4 | internal/auditlog | 33.8 | Compliance evidence |
| 5 | internal/federation | 39.2 | **Unauthenticated workload token exchange is 0 %** |

## Frontend and SDK (from inventory)

| Repo / app | Runner | Files / cases | Coverage gate | In CI? | Depth |
|---|---|---|---|---|---|
| web/identity | Vitest 3.2.6 + jsdom | 37 / 223 | none (no thresholds in `vite.config.ts`) | `npm run test:cov` in `ci.yml` frontend job; coverage not uploaded | 🟨 Open-redirect `returnTo` negatives are strong (`oauthRedirect.test.ts`). **No state-mismatch test** for `consumePendingOAuthFlow` (`oauthFlow.ts:86-97`). All `pages/oauth/*` are untested. CSRF wiring in `services/api/client.ts:60-67` has zero tests. |
| web/console | Vitest | 150 / 1063 | none | same | 🟨 `OAuthCallbackPage.tsx` and `oauth-session.ts` are untested. 4 of 6 tests in `client.reauth.test.ts` regex the source text instead of exercising behaviour. |
| maintainerd-sdk (Go) | go test | 4 files | none | **no CI** (no `.github/`) | ⬜ `auth/verifier.go` (JWT/JWKS verification), `discovery.go` and `tokensource.go` are untested. |
| maintainerd-sdk-javascript | Vitest, thresholds 100/75 | 10 / 50 | thresholds never enforced (`test:cov` not run) | only `publish.yml` on tag `v*` | ✅ Negatives for `alg=none`, expired, wrong aud/iss, unknown kid, nonce and state mismatch. All network is mocked. |
| maintainerd core (`authctrl`, `platform/authz`, `setup`) | go test -race | 32 + 11 + 33 tests | — | yes | 🟨 All fakes. `SDKVerify` is never exercised. Core's copy of the auth protos differs from auth's in 10 shared files, and there is no contract test. |

## Re-audit 2026-11-28

| Item | Value |
|---|---|
| Command | `GOMAXPROCS=2 go test -p 1 -count=1 -cover ./...` (unit tier, once; RAM-limited machine, no `-race`, no profile so no total) |
| Result | **All packages PASS** (EXIT 0). Packages with no test files: `docs`, `internal/authctx`, `internal/platform/model`, `internal/platform/templates/emailtemplate`; `internal/platform/retry` has statements and 0 % |
| Per-package numbers | Identical to the 2026-10-15 table (code unchanged), e.g. oauth 77.1, middleware 77.9, jwt 87.0, dpop 96.8, crypto 91.0, authn 83.4, iam 95.4, client 85.5, mfa 70.5, idp 74.7, federation 39.2, invite 42.5, webhook 70.3, auditlog 33.8, dashboard 20.0, event 7.5, platform/security 65.2, server 68.4, app 17.7, cmd/server 23.7 |
| Integration compile | `go test -tags integration -run '^$'` per package: `cache` and `repository` still **fail to build**; `middleware` and the root package build |
| E2E compile | builds; still stub handlers only |
| Guard strength | 44 guards measured by deletion: 31 killed, 13 survived (see SECURITY-TEST-MATRIX re-audit) |
| New ticket | TST-028: minted claims (`aud`, `acr`) and the external-host client → protected-route round-trip are untested |
