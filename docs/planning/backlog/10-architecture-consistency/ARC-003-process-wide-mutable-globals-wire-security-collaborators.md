# ARC-003: Process-wide mutable globals and function-variable seams wire security collaborators, set from five places, with different nil semantics

| Field | Value |
|---|---|
| Status | 🟨 Partial (every row of the globals table is settled; the function-variable seams are left) |
| Type | Architecture · Security-relevant design · Testability |
| Severity | High |
| Confidence | Confirmed (the race/ordering risk is inferred from the code shape and was not reproduced) |
| Component | `internal/platform/{middleware,security,jwt,email,sms,signedurl,crypto,config}`, `internal/{authn,oauth,shared,iam}`, `internal/app/services.go`, `internal/app/issuer_allowlist.go`, `internal/server/{rest,handlers}.go`, `cmd/server/bootstrap.go` |

## Summary
`architecture.md` promises DI that is "manual and constructor-based — no frameworks, no reflection, **no globals**". In reality about 23 process-wide mutable globals carry security-relevant collaborators: tenant resolvers, session validator, rate-limiter Redis client, JTI denylist checker, issuer allowlist, CORS registry, step-up TTL reader, DPoP binder, audit hooks and Redis template caches. A further 94 package-level function variables exist as test seams. The globals are written from **five** different files at different boot phases. When one is unset, the behaviour depends on the global:
- the session validator and the rate limiter **fail open**;
- DPoP and the broker resolvers fail closed;
- the tenant resolvers silently fall back to a weaker check;
- `shared.TenantRefResolver` returns `uuid.Nil`.

Only 2 of them are mutex-guarded. The globals are why the suite has only 20 `t.Parallel()` calls across 541 test files. They also mean any second construction path, test harness or future worker can run with a guard silently disabled.

## Evidence
Fail-open when unwired (`internal/platform/middleware/session_middleware.go:20-24,70-73` and `internal/platform/security/security.go:410-415`):
```go
var defaultSessionValidator SessionValidator
func SetSessionValidator(svc SessionValidator) { defaultSessionValidator = svc }
…
func validateSessionWith(svc SessionValidator, w http.ResponseWriter, r *http.Request) bool {
	if svc == nil {
		return true
	}
// security.go
	if rateLimiterClient == nil {
		limiterNotConfigured("CheckRateLimit")
		return nil // see limiterNotConfigured for why this stays fail-open
	}
```
Fail-closed for a sibling global (`internal/platform/middleware/dpop_binding.go:30-40`): "Until this is called, a sender-constrained token cannot be used at all: the enforcement below fails closed".

Five wiring sites (excerpts):
```go
security.InitRateLimiter(redisClient)                       // cmd/server/bootstrap.go:81
jwt.SetJTIChecker(func(ctx context.Context, jti string) …   // cmd/server/bootstrap.go:108
jwt.SetAcceptedIssuers(domains)                             // internal/app/issuer_allowlist.go:59
middleware.SetSessionValidator(sessionSvc)                  // internal/app/services.go:247
email.RedisClient = application.RedisClient                 // internal/server/rest.go:59
authn.SetTenantResolver(authnTenantResolverAdapter{…})     // internal/server/handlers.go:173
```

## Target pattern
TARGET-ARCHITECTURE R15. Every collaborator is a constructor argument of the middleware, service or handler that uses it. Middleware becomes a struct (`middleware.New(deps)`) built in `internal/server`. Required security deps are checked once at construction and boot fails if one is missing. Function seams are replaced by small injected interfaces (`Clock`, `IDGenerator`, `Hasher`, `Signer`). Reference: `internal/tenant/service_tenant.go` (UoW injected), `internal/platform/apperror` (no state).

## Checklist — process-wide globals
| # | Global (declaration) | Set at | When nil | Sync | Status |
|---|---|---|---|---|---|
| 1 | `authn.publicTenantResolver` (`internal/authn/service_client.go:26`) | `internal/server/handlers.go:173` | subdomain tenant not enforced (`service_client.go:82-84` returns nil,nil) | none | ✅ Done |
| 2 | `oauth.authorizeTenantResolver` (`internal/oauth/service_authorize.go:54`) | `internal/server/handlers.go:177` | falls back to session binding (`:79-81`) | none | ✅ Done |
| 3 | `oauth.brokerProviderResolver`, `brokerCallbackResolver`, `brokerAccountLinkVerifier` (`service_broker.go:27,39,49`) | `internal/app/services.go:399,403,410` | `server_error` (fail closed) | none | ✅ Done |
| 4 | `oauth.logoutTokenReplayStore` (`service_session.go:83`) | `internal/app/services.go:513` | per-process in-memory guard (`:101-103`), useless across replicas | none | ✅ Done |
| 5 | `oauth.workloadIdentityExchanger` (`service_workload_federation.go:13`) | `internal/app/services.go:435` | grant type silently unsupported | none | ✅ Done |
| 6 | oauth in-memory singletons `clientJWKSCache` (`client_jwks.go:33`), `assertionReplayGuard` (`client_assertion_replay.go:31`), `logoutTokenReplayGuard` (`service_session.go:31`) | init | per-process state | mutex | ✅ Done (key sets and both replay guards are injected) |
| 7 | `middleware.defaultSessionValidator` (`session_middleware.go:20`) | `internal/app/services.go:247` | **validation skipped** | none | ✅ Done |
| 8 | `middleware.registeredCORSOrigins` (`cors.go:20`) | `internal/app/services.go:254` | env-only origins | none | ✅ Done |
| 9 | `middleware.stepUpTTLReader` (`jwt_middleware.go:225`) | `internal/server/rest.go:58` | 300 s default | none | ✅ Done (`StepUpTTLMiddleware`, on every request) |
| 10 | `middleware.dpopBindingValidator`, `dpopRequestURL` (`dpop_binding.go:26-27`) | `internal/server/handlers.go:200` | fail closed | none | ✅ Done (`DPoPBindingMiddleware`, on every request) |
| 11 | `middleware.OnAccessDenied` (`permission_middleware.go:18`) | `internal/app/services.go:486` | denial not recorded | none | ✅ Done (`AccessDeniedMiddleware`, on every request) |
| 12 | `middleware.trustedProxyNets/trustAllProxies` (`security_middleware.go:185-187`) | env via `sync.Once` | defaults | once | ✅ Kept: read from the process environment |
| 13 | `security.rateLimiterClient` (`security.go:336`) | `cmd/server/bootstrap.go:81` | **brute-force protection off** (warn once) | none | ✅ Kept: one Redis per process, and boot fails without it |
| 14 | `security.OnAccountLockout` (`security.go:342`), `OnNewDeviceLogin`/`OnImpossibleTravel` (`threat.go:25-26`) | `internal/app/services.go:443,455,469` | no event | none | ✅ Done (`OnAccountLockout` removed 2026-12-25; the threat signals are returned to the login service, which records them) |
| 15 | `jwt` key store `defaultKeyStore` (`jwt.go:78`), `jtiChecker` (`jwt.go:183`) | `InitJWTKeys`, `cmd/server/bootstrap.go:108` | denylist not consulted | RWMutex | ✅ Kept: one key set per process; see the fix of 2026-12-26 |
| 16 | `jwt` accepted-issuer allowlist (set via `jwt.SetAcceptedIssuers`) | `internal/app/issuer_allowlist.go:59` | see TOK-013 | n/a (file not reviewed) | ✅ Done (the allowlist was removed) |
| 17 | `email.RedisClient` (`platform/email/template.go:15`), `sms.RedisClient` (`platform/sms/template.go:15`) | `internal/server/rest.go:59-60` | template cache off | none | ✅ Done |
| 18 | `signedurl.defaultSigner` (`signedurl.go:59`) | init | n/a | RWMutex | ✅ Kept: one secret per process |
| 19 | `config` secret-manager singleton (`platform/config`, `activeSecretManager`) | config init | n/a | none | ✅ Kept: process configuration |
| 20 | `shared.tenantRefResolver` (`internal/shared/tenant_ref.go:21`) | `internal/app/services.go:259` | `uuid.Nil` / `0` returned (`tenant_ref.go:31-33,53`) | none | ✅ Done (carried by the request) |
| 21 | `authn.warnedCaptchaUnenforceableTenants` (`service_register.go:173`) | runtime | n/a | `sync.Map` | ✅ Kept: it only stops a repeated log line |
| 22 | iam package-level setters on interface values `SetPolicyTenantDirectory`, `SetPolicyVersionHistory`, `SetServiceEventService` (`service_policy.go:158,168`, `service_service.go:99`) | `internal/app/services.go:417-426` | silently no-op if the value is not the concrete type | n/a | ✅ Done |

## Checklist — function-variable seams (94 total; production code)
| # | Package | Seams (declaration lines) | Status |
|---|---|---|---|
| 1 | `internal/authn` (16) | `service_register.go:31-40,162`, `service_reset_password.go:62`, `service_sms_login.go:29-30,344`, `service_email_verification.go:49`, `service_forgot_password.go:43`, `token_helper.go:54-56` | ⬜ Todo |
| 2 | `internal/mfa` (14) | `service_mfa.go:53-60`, `service_webauthn.go:30-39`, `handler_mfa.go:23-24` | ⬜ Todo |
| 3 | `internal/oauth` (11) | `service_register.go:27-28`, `service_session.go:25`, `startup_signing_key.go:33,60` and the token/exchange service seams | ⬜ Todo |
| 4 | `internal/idp` (10) | `service_federation.go:104-130`, `service_saml_slo.go:23`, `http_client.go:29` | ⬜ Todo |
| 5 | `internal/user` (6) | `service_account.go:66-74`, `service_user.go:30` | ⬜ Todo |
| 6 | `internal/setup` (5) | `service_setup.go:27-28,795`, `bootstrap_config.go:19`, `deps.go:59` | ⬜ Todo |
| 7 | `internal/client` (3), `internal/federation` (3) | `service_client.go:356-358`; `service_workload_exchange.go:45,86`, `http_client.go:27` | ⬜ Todo |
| 8 | `internal/platform/crypto` | exported mutable `EncryptAtRest`, `DecryptAtRest`, `EncryptBytes`, `DecryptBytes`, `GenerateOTP`, `GenerateIdentifier`, `GenerateRandomString` (`encrypt.go:20,42,128,140`, `otp.go:11`, `rand.go:13,31`) | ⬜ Todo |
| 9 | `internal/platform/{jwt,email,signedurl,runner,config}` | `jwt.go:222,661,829`, `email.go:24`, `signedurl.go:107,191`, `runner/seeder.go:8`, `runner/key_rotation.go:13`, cloud-client factories in `platform/config` | ⬜ Todo |
| 10 | `cmd/server/workers.go:19-26` | 8 worker starter seams | 🟨 Partial (bootstrap-only, acceptable) |

## How to enforce going forward
- `tests/arch/globals_test.go`: parse every non-test file under `internal/` and fail on any new package-level `var` whose type is an interface, func, pointer or map. The current list is the allow-list and it may only shrink.
- `forbidigo` for `^func Set[A-Z]\w*\(` at package level, and for assignments to `security\.On|middleware\.On|\.RedisClient =`.
- Once the globals are gone, turn on `t.Parallel()` (paralleltest linter) and run `go test -race ./...` in CI.

## Related
AUN-002, TOK-013 (issuer allowlist per process), PLT-012 (`APP_ENV` silently disables hardening), ARC-002, ARC-012

## Note 2026-11-28 (TEN-001 fix)

Checked rows 1–2 (`authn.publicTenantResolver`, `oauth.authorizeTenantResolver`, set at `internal/server/handlers.go:173,177`). They are **not** the TEN-001 root cause, and they were left in place.
- They drive the host↔client **binding** check: is this client allowed on this subdomain?
- TEN-001 was about tenant **policy** (IP, status, maintenance) being keyed on the host.

The pre-auth gates are now keyed on the client's tenant through a constructor-injected resolver (`server.Application.TenantGateResolver`, built in `internal/app/adapters_tenant_gate.go`). They no longer depend on either global. They still treat a nil resolver as a no-op, so routers built from a bare `Application{}` in tests keep working.

Moving rows 1–2 to constructor injection means changing the authn and oauth service constructors, which is outside this fix's scope. Both rows stay ⬜ Todo.

## Fix 2026-11-28
Branch commit 239d2fa1. `oauth.SetTenantResolver` and the `authorizeTenantResolver` global are deleted. `NewOAuthAuthorizeService` now takes the `TenantResolver`, and `resolveRequestTenantID(ctx, resolver)` receives it from the service. The single resolver adapter moved from `internal/server/adapters_authn_tenant.go` to `internal/app/adapters_tenant_resolver.go`. It is built next to the tenant service and handed to the server as `Application.PublicTenantResolver`, where it still feeds `authn.SetTenantResolver` (a `shortcut:` comment in `server/handlers.go`). Preserved: a nil resolver still means session-tenant binding only. Tests: the `TestOAuthAuthorizeService_RequestHostTenantBinding` cases and `tenant_login_host_test` now inject the resolver through the constructor via `newOAuthAuthorizeSvc`. oauth, server and app pass. Left: inject the authn resolver into the 7 authn services that call `resolvePublicClient`; this is best done together with the ARC-012 constructor reshaping. The other globals in the checklist are untouched.

## Fix 2026-11-28
Not changed. Injecting the authn host-to-tenant resolver means a new constructor argument on 7 authn services: about 200 call sites in tests (magic link 40, register 48, reset 30, email verification 33, forgot 24, login 16). Do it together with the ARC-012 constructor reshaping, as the earlier pass said.

## Fix 2026-11-28 (follow-up)
Commit e4673c09. Row 1 (`authn.publicTenantResolver`) is gone, as the lead decided.
- `authn.SetTenantResolver` and the package global are deleted. The eight authn services that resolve a public client take `TenantResolver` as a constructor argument right after `clientRepo`: `NewLoginService`, `NewRegistrationService`, `NewRegistrationContextService`, `NewMagicLinkService`, `NewSMSLoginService`, `NewEmailVerificationService`, `NewForgotPasswordService`, `NewResetPasswordService`. `resolvePublicClient` and `resolveClientForContext` take it as a parameter.
- Wired once in `internal/app/services.go` (the same `tenantResolverAdapter` the oauth authorize service gets; the tenant service is now built before the authn services). The `shortcut:` in `server/handlers.go` and the now-unused `Application.PublicTenantResolver` / `svcs.publicTenantResolver` fields are removed.
- Preserved: a nil resolver still means "no subdomain enforcement" (tenant_id ignored on the public surface), which is what unit tests that do not exercise subdomains rely on. ~180 test call sites were updated mechanically (a `nil` argument, inserted by an AST tool), and the `withTenantResolver` test helper that swapped the global is replaced by passing the resolver.
- Tests: `TestPublicTenantResolver_IsInjectedThroughTheConstructor` (a service built with a resolver refuses a foreign client on the host; one built without never consults any resolver), and the `TestResolvePublicClient_*` cases now pass the resolver explicitly.
- No DB change. Packages: authn, app, server, tests/arch pass.
- Still open: rows 3–22 and the function-variable seams.

Checklist row 7 (`middleware.defaultSessionValidator`) → ✅ Done.

## Fix 2026-12-05
Commits d0384640, a4d50b46. Rows 3, 4, 5, 8 and 20 done; `app.NewApp` no longer touches any package state that broke a second App (the setup-race workaround is deleted).
- Row 8: `middleware.SetCORSOriginResolver` and its global are deleted. `CORSMiddleware(registry)` takes the client registry; the public router passes `Application.CORSOrigins` (built in `internal/app/services.go`). `InternalCORSMiddleware` has no registry at all.
- Row 20: `shared.SetTenantRefResolver` and its global are deleted. `shared.WithTenantRefs(ctx, r)` carries the resolver on the request; `middleware.TenantRefsMiddleware(Application.TenantRefs)` is mounted at the root of the internal and public routers, and `authenticateAndAuthorizeGRPC` installs it first. The `tenant_id` ID-token claim in `oauth/service_token.go` now resolves on the request ctx instead of `context.Background()`.
- Row 3: the four broker globals are one `oauth.BrokerDeps` argument of `NewOAuthAuthorizeService`; the upstream token exchanger (IDP-029, same shape) is a `NewOAuthTokenExchangeService` argument.
- Row 4: the logout-token replay store is a `NewOAuthSessionService` argument (`appCache`).
- Row 5: the workload-identity exchanger is a `NewOAuthTokenExchangeHandler` argument, exposed as `Application.OAuthWorkloadExchanger`.
- `tests/integration/setup_race_test.go` no longer rebuilds the App in a cleanup; `TestSetup_ConcurrentBootstrapHasOneWinner` followed by `TestTenantSuspension_LocksOutTheTenantButNotRootIT` pass in one `-run`.
- Preserved: every nil collaborator keeps its old meaning (no registry = env origins only, no resolver = resolves nothing, no broker dep = server_error, no upstream exchanger = subject_issuer refused, no WIF exchanger = standard RFC 8693 path, no replay store = in-process guard).
- Left, and why: row 6 (in-memory singletons) and `SetClientAssertionReplayStore` need the store threaded through `authenticateOAuthClient` (11 callers across oauth services); rows 11, 13, 14 (`middleware.OnAccessDenied`, `security.rateLimiterClient`, `security.On*`) live in the free-function security package and need it turned into an injected component; rows 9, 17 (`SetStepUpTTLReader`, `email/sms.RedisClient`) are still written by `internal/server/rest.go`; rows 15, 16, 19, 22 and the function seams untouched. All are pinned by the new arch rule below.

**Tests:** new `tests/arch` rule `TestCompositionRootInstallsNoPackageState` (internal/app and internal/server may not assign another package's var or call a Set* that writes one; 8 entries left, may only shrink). `TestPackageSettersOnlyShrink` allow-list shrank by 9. Route golden regenerated: the only change is `TenantRefsMiddleware` inserted after `CrossTenantPolicyMiddleware` on all 482 internal/public routes (checked by script; no guard lost or weakened). Unit: shared, platform/middleware, server, app, federation, authn, oauth, client, tests/arch. Integration: `-run 'TestSetup_ConcurrentBootstrapHasOneWinner|TestTenantSuspension_LocksOutTheTenantButNotRootIT'` passes without the workaround.

**DB:** none

## Fix 2026-12-05 (arc-group-1)
Commits 752c00ad, 7d64e93d, d6e64b4d, c9360318 (branch `arc-group-1`). Seven package-level type-assertion setters are gone. Each collaborator is now a field of a constructor deps struct, wired once in `internal/app/services.go`:
- `federation.SetAccessTokenLifetime` → `WorkloadIdentityFederationDeps.Lifetime` (shared with ARC-002).
- `authn.SetResetLockoutRepository`, `authn.SetResetTrustedDeviceRevoker` → `ResetPasswordServiceDeps.LockoutRepo` / `.TrustedDevices`. The variadic `refreshRevoker` became `.RefreshRevoker`.
- `tenant.SetMemberInviter`, `SetMemberSecurityNotifier`, `SetMemberAccessInvalidator` → `TenantMemberServiceDeps.Inviter` / `.Notify` / `.AccessInvalidator`. The variadic provisioner became `.Provisioner`. The invite service is now built before the member service so it can be passed in.
- `tenant.SetTenantCacheInvalidator` → `TenantServiceDeps.CacheInvalidator`. The variadic seeder became `.Seeder`.
- Preserved: a nil collaborator keeps its old meaning in each case (no lockout clear, no trusted-device revoke, no invite sender, no notice, no cache drop). The setters skipped nil, and an unset field is nil.
- Left: the nine iam setters (row 22 and `SetPolicyUserRepository`, `SetPolicyRoleAttachments`, `SetRolePolicyRepositories`, `SetAPIAuthzInvalidator`, `SetServiceAuthzInvalidator`, `SetServiceUserRepository`); their constructors have 37–78 call sites each and belong with the ARC-012 deps-struct pass. Also left: `oauth.SetClientAssertionReplayStore`, `jwt.SetJTIChecker`/`SetKeyRefresher`, and `middleware.SetStepUpTTLReader` (row 9; moving it to the request means a new root middleware on every route, which changes the route golden). Rows 6, 10–19, 21 and the function seams are untouched.

**Tests:** `TestPackageSettersOnlyShrink` allow-list −7. `TestConstructorsTakeNoVariadicDeps` allow-list −3 (`NewResetPasswordService`, `NewTenantMemberService`, `NewTenantService`). Test call sites moved to the deps structs mechanically. Tests that rewired a built service now set the field (same package). Unit: authn, tenant, federation, app, server, cmd/server, tests/arch.

**DB:** none

## Fix 2026-12-05 (arc-group-1, iam)
Branch `arc-group-1` (third pass, shared with ARC-002 row 1). Row 22 is done, and so are the other six iam setters the previous pass left. All nine package-level type-assertion setters are gone; each collaborator is a field of the service's new deps struct, wired once in `internal/app/services.go`:
- `SetPolicyTenantDirectory`, `SetPolicyVersionHistory`, `SetPolicyUserRepository`, `SetPolicyRoleAttachments` → `PolicyServiceDeps.TenantDirectory` / `.History` / `.UserRepo` / `.RolePolicyRepo`.
- `SetServiceEventService`, `SetServiceAuthzInvalidator`, `SetServiceUserRepository` → `ServiceServiceDeps.EventService` / `.AuthzInvalidator` / `.UserRepo`.
- `SetAPIAuthzInvalidator` → `APIServiceDeps.AuthzInvalidator`.
- `SetRolePolicyRepositories` → `RoleServiceDeps.PolicyRepo` / `.RolePolicyRepo`.
- The variadic `eventService`, `authEventService` and `authzInvalidator` arguments became deps fields. The `cacheInvalidator` argument of `NewRoleService` and `NewPermissionService` was accepted and never stored, so it is dropped.
- Preserved: a nil collaborator keeps its old meaning in each case (no directory → MRN resources refused, no user repo → containment fails closed, no history → history disabled, no role-policy repos → attach/detach fail closed, no invalidator → the no-op one, no auth-event service → the no-op one). The setters skipped a non-matching type, and an unset field is nil.
- Left: `oauth.SetClientAssertionReplayStore`, `jwt.SetJTIChecker`/`SetKeyRefresher` and `middleware.SetStepUpTTLReader` (the 4 entries left in `TestPackageSettersOnlyShrink`); rows 6, 9–19, 21 and the function seams.

**Tests:** `TestPackageSettersOnlyShrink` allow-list −9. `TestNewIAMServices_WireTheirDeps` checks the deps reach the service, and that an unset invalidator is the no-op one. `TestSetPolicyRoleAttachments` went with the setter it tested. Test call sites moved to the deps structs mechanically, through `mustNew<Kind>Service` helpers that supply a discarding recorder; tests that rewired a built service now set the field (same package). Unit: iam, app, server, cmd/server, tests/arch.

**DB:** none

## Fix 2026-12-05 (arc-group-1, oauth replay guards)
Branch `arc-group-1` (eighth pass of the group). `oauth.SetClientAssertionReplayStore` and its global are deleted, and so are the two package-level replay guards of row 6.
- `oauth.ClientAssertionReplay` (`internal/oauth/client_assertion_replay.go`) holds the shared JTI store and the per-process fallback guard. `oauth.NewClientAssertionReplay(store)` builds it.
- `internal/app/services.go` builds one, over `appCache` as before, and hands the same value to `NewOAuthTokenService`, `NewOAuthPARService`, `NewOAuthDeviceService`, `NewOAuthCIBAService` and `NewOAuthTokenExchangeService` (a new argument before the variadic settings repository). A jti spent at one endpoint is spent at all of them, as with the old global.
- `authenticateOAuthClient`, `verifyClientCredentials`, `authenticatePrivateKeyJWT`, `authenticateClientSecretJWT` and `validateAssertionClaims` take the request `ctx` and the replay check. The store call used `context.Background()` (a `shortcut:` comment); it now runs on the request context (ARC-008).
- The logout-token guard (`logoutTokenReplayGuard`) is now part of `oauthSessionService`: `NewOAuthSessionService` builds a `logoutTokenReplay` over the store it already took.
- Preserved: a nil store still falls back to the per-process guard; a store error still fails closed; the keys, TTLs and error texts are unchanged.
- One deliberate difference: a service built without any replay check (only possible through a struct literal in a test) now refuses every client assertion and logout token instead of using a package guard. The constructors and `internal/app` always build one.
- Left: `clientJWKSCache` (row 6; a read-through cache of public keys, which needs a JWKS fetcher threaded through `findClientJWK`), `jwt.SetJTIChecker` / `SetKeyRefresher`, `middleware.SetStepUpTTLReader` (row 9), rows 10–19, 21 and the function seams.

**Tests:**
- `internal/oauth/client_assertion_replay_test.go`: `TestClientAssertionReplay_SharedStore` and `TestClientAssertionReplay_LocalGuardCoversWholeValidity` use the injected type; new `TestClientAssertionReplay_UnwiredFailsClosed` and `TestClientAssertionReplay_SharedAcrossServices`.
- `internal/oauth/logout_replay_test.go`: `TestLogoutTokenReplayUsesTheSharedStore` uses the injected type, plus an "unwired check refuses the token" case.
- `tests/arch`: `TestPackageSettersOnlyShrink` allow-list −1 (`oauth.SetClientAssertionReplayStore`); `TestCompositionRootInstallsNoPackageState` allow-list −1.
- Unit: oauth, app, server, cmd/server, tests/arch. `go vet -tags integration ./tests/integration/...` and `go vet -tags e2e ./tests/e2e/` are clean; no integration test builds these services. The route golden is unchanged.

**DB:** none

## Fix 2026-12-05 (arc-group-1, template caches)
Branch `arc-group-1`. Row 17 is done: `email.RedisClient` and `sms.RedisClient` are deleted, and `internal/server` no longer writes them.
- `email.TemplateCache` and `sms.TemplateCache` (`internal/platform/{email,sms}/template.go`) wrap the Redis client. `NewTemplateCache(nil)` is nil, and a nil cache reads the database every time and invalidates nothing, which is what an unset global did.
- `RenderTemplate(db, cache, name, tenantID, data)` and `email.SendSecurityNotice(ctx, db, cache, …)` take the cache; `InvalidateTemplateCache(tenantID, name)` became `(*TemplateCache).Invalidate(tenantID, name)`.
- `internal/app/services.go` builds one email and one SMS cache over the app's Redis client and passes them to every service that renders or edits a template:
  - deps-struct fields: `MFAServiceDeps.EmailTemplates`/`.SMSTemplates`, `AccountServiceDeps.EmailTemplates`/`.SMSTemplates`, `UserServiceDeps.EmailTemplates`, `DataErasureServiceDeps.EmailTemplates`, `idp.FederationServiceDeps.EmailTemplates`, `ResetPasswordServiceDeps.EmailTemplates`;
  - positional arguments: `NewEmailTemplateService(repo, cache, audit)`, `NewSMSTemplateService(repo, cache, audit)`, `NewOAuthCIBAService`/`NewOAuthDeviceService` (after the replay check), `NewSMSLoginService` (after the minter), `mfa.NewWebAuthnService` (last);
  - the tenant member notice closure and the authn account-link adapter (`newAccountLinkIdentityLinker`).
- Preserved: cache keys, TTL and the nil fallback are unchanged. One difference: the caches used to be installed by `StartRESTServer`, so a render before it ran (gRPC-only or worker paths in tests) read the database. They now exist from `initServices`, for every path. This affects only how often the database is read.
- Left: rows 10, 12, 13, 15, 16, 18, 19, 21, the `clientJWKSCache` part of row 6 and the function seams. `TestCompositionRootInstallsNoPackageState` still lists `middleware.OnAccessDenied`, the three `security.On*` hooks and `middleware.SetStepUpTTLReader`; those reach free-function middleware, so moving them needs a request-scoped carrier (a route-golden change) or the middleware-struct reshaping.

**Tests:**
- `internal/platform/sms/template_test.go` and `internal/platform/email/template_plain_test.go` pass the cache instead of swapping the global; new `TestNewTemplateCache_NilClientIsNoCache`.
- `internal/branding/service_template_cache_test.go` (`TestTemplateDelete_InvalidatesRenderCache`) builds both template services with an injected cache over miniredis and checks a delete drops only that entry.
- `tests/arch`: the `TestCompositionRootInstallsNoPackageState` allow-list is down by 2 (`email.RedisClient`, `sms.RedisClient`).
- Unit: platform/email, platform/sms, branding, oauth, authn, user, mfa, idp, app, server, cmd/server, tests/arch. `go vet -tags integration ./tests/integration/... ./internal/server` and `go vet -tags e2e ./tests/e2e/` are clean. The route golden is unchanged.

**DB:** none

## Fix 2026-12-25
Row 14, in part: `security.OnAccountLockout` is removed. The login service logs the lockout event through its own auth-event service. A second app instance in one process used to redirect every lockout to its own database, which the integration suite showed (DAT-030). `OnNewDeviceLogin` and `OnImpossibleTravel` stay.

## Fix 2026-12-26

Rows 9, 11 and 14. `internal/app` and `internal/server` no longer install any state in another package: the `TestCompositionRootInstallsNoPackageState` list is empty, so a new one fails the build.

- `security.RecordLoginThreatSuccess` returns the signals it raised (`LoginSignals`), and the login services record them (`authn.recordLoginThreatSuccess`). `OnNewDeviceLogin` and `OnImpossibleTravel` are gone.
- `middleware.OnAccessDenied` and `SetStepUpTTLReader` are replaced by `AccessDeniedMiddleware` and `StepUpTTLMiddleware`, mounted with the other request dependencies in `mountRequestDependencies`.

Why it matters: each of these was one slot for the whole process. A second application in it (a test, a worker) took over the first one's events without an error. That happened to `OnAccountLockout` on 2026-12-25.

**Tests:** `TestRecordLoginThreatSuccess_ReportsSignals`, `TestPermissionMiddleware_RecordsTheDenial`, `TestRequireStepUp_TenantTTLWindow`; the route golden table shows both middlewares on every internal and public route and no other change.

CI follow-up: `TestRouteAuthz_PrivilegeMutationsNeedStepUp` accepted any middleware with "StepUp" in its name, so `StepUpTTLMiddleware` (on every route) would have satisfied it. It now requires `RequireStepUp` itself; removing that gate from `PUT /permissions/{uuid}` fails it.

## Fix 2026-12-26 (rows 6, 10, and the rest of the table)
- Row 10: `DPoPBindingMiddleware` puts the proof check on the request, with the other request dependencies. Without it a bound token is still refused.
- Row 6: `clientKeySets` (OAU-045).
- Rows 12, 13, 15, 18, 19 and 21 stay process-wide on purpose. They come from the process's own environment (proxy ranges, Redis, signing keys, the link secret, the secret manager) or only throttle a log line. The jti denylist lookup (row 15) stays with the key set: carried by the request, a path that forgot it would skip revocation without an error.

**Tests:** the DPoP tests run through the middleware; the route golden table shows it on every internal and public route and no other change.
