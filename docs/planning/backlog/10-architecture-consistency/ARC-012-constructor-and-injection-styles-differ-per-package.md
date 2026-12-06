# ARC-012: Constructor and injection styles differ per package — positional mega-signatures, variadic optional deps, "nil → feature disabled", post-construction setters

| Field | Value |
|---|---|
| Status | 🟨 Partial (positional mega-constructors and mega-methods, remaining setters and package-level type-assertion setters still open) |
| Type | Consistency · Maintainability · Security-relevant design |
| Severity | Medium |
| Confidence | Confirmed |
| Component | `internal/{authn,user,client,idp,mfa,iam,tenant,setup,branding,notifier,secpolicy,authevent,oauth}`, `internal/app/services.go`, `internal/server/handlers.go` |

## Summary
There is no one way to give a component its dependencies, or a service method its input. Five styles coexist:
1. Positional constructors with 9–17 arguments (`NewAccountService`: 17; `NewClientService`: 15).
2. Variadic "optional" trailing dependencies (`seeder ...TenantSeeder`, `securitySettingRepo ...secpolicy.SecuritySettingRepository`).
3. Post-construction `Set*` methods, added "so the constructor signature and its many call sites stay unchanged".
4. Package-level type-assertion setters on interfaces (`iam.SetPolicyVersionHistory(svc, repo)`), which silently do nothing if the value is wrapped.
5. Dependencies whose nil value **disables a security control**, documented only in a field comment: login MFA, lockout tracking, persistent revocation, password-expiry check, password history.

Service inputs are just as split. Some methods take 13–19 positional strings and pointers (`clientService.Update`); others take an input struct (`federation`, `idp`, `setup`). With 19 positional parameters a swapped argument still compiles, and an optional security dep is one missed setter away from "off".

## Evidence
Nil-disables-security, injected by setter (`internal/authn/service_login.go:86-90,122-127`):
```go
	securitySettingRepo  secpolicy.SecuritySettingRepository // nil → skip expiry check
	mfaAuthenticator     MFAFactorAuthenticator              // nil → login MFA disabled
	lockoutRepo          UserLockoutRepository // nil → lockout tracking disabled
	tokenRevoker         AccessTokenRevoker    // nil → persistent revocation skipped
// SetMFAFactorAuthenticator injects the MFA factor verifier used by the login
// MFA second step. Optional dependency (separate setter so the constructor
// signature and its many call sites stay unchanged); nil → login MFA disabled.
```
19 positional parameters (`internal/client/service_client.go:1086`) vs an input struct (`internal/federation/handler_workload_identity_federation_grpc.go:108`, `h.service.Create(ctx, tenantID, WorkloadIdentityFederationCreateInput{…})`).

A silent no-op setter (`internal/iam/service_policy.go:168-172`):
```go
func SetPolicyVersionHistory(svc PolicyService, repo PolicyVersionHistoryRepository) {
	if s, ok := svc.(*policyService); ok {
		s.historyRepo = repo
	}
}
```

## Target pattern
TARGET-ARCHITECTURE R15.
- `New<Thing>(deps <Thing>Deps) (*<thing>, error)`. The deps struct has named fields. The constructor validates that every required field is non-nil, and **security controls are never optional**: use an explicit `NoopX` value in tests, not nil.
- Service methods take `(ctx, tenantID, <Op>Input)`.
- No `Set*` after construction, no variadic deps, no package-level type-assertion setters.
- Tests build deps structs with mocks, which removes the "many call sites" argument that motivated the setters.

## Checklist
| # | File / package | Current style | Status |
|---|---|---|---|
| 1 | `internal/user/service_account.go:165` `NewAccountService` | 17 positional deps | ✅ Done |
| 2 | `internal/client/service_client.go:435` `NewClientService` | 15 positional deps | ⬜ Todo |
| 3 | `internal/user/service_user.go:175` `NewUserService` (+ `:169-172` nil → defaults/skip history/skip events) | 14 deps, nil-optional | ✅ Done |
| 4 | `internal/idp/service_federation.go:271`, `internal/authn/service_register.go:73` (+`:63-64` nil comments) | 13 deps each | ⬜ Todo |
| 5 | `internal/mfa/service_mfa.go:214` (+ `SetGeoResolver`), `internal/setup/service_setup.go:76`, `internal/iam/service_role.go:130`, `internal/authn/service_login.go:93`, `internal/idp/service_registration_flow.go:132`, `internal/oauth/service_authorize.go:205` and the oauth token-service constructor (`:83`) | 9–11 deps | ⬜ Todo |
| 6 | `internal/authn/service_login.go:86-90,125-137` | `SetMFAFactorAuthenticator`/`SetUserLockoutRepository`/`SetTokenRevoker`, nil disables controls | ⬜ Todo |
| 7 | `internal/authn/service_reset_password.go:26-27`, `service_session.go:54,60`, `service_email_verification.go:59-61`, `service_magic_link.go` (`SetLoginCoordinator`), `service_sms_login.go` (`SetMFACoordinator`) | nil-optional / variadic / setter | ⬜ Todo |
| 8 | `internal/tenant/service_tenant.go:75`, `service_member.go:70` | variadic `seeder`/`userProvisioner`; silent `newDirectUnitOfWork` fallback whose `DeleteTenantCascade` is a no-op (`unit_of_work.go:55-57`) | ⬜ Todo |
| 9 | `internal/authevent/service_event.go:92`, `internal/user/handler_user.go:45` | variadic optional deps | 🟨 Partial (`NewUserHandler` done) |
| 10 | `internal/iam/service_policy.go:158,168`, `service_service.go:99` | package-level type-assertion setters | ⬜ Todo |
| 11 | `internal/tenant/handler_tenant.go` (`SetSurfaceClientReader`, `SetClientBrandingReader`, `SetSurfaceConnectionsReader`), `internal/user/handler_profile.go:34` (`SetUserRepo`), `internal/user/handler_user.go` (`SetLockoutClearer`), the oauth token handler's `SetDPoPNonceGate` (`internal/server/handlers.go:213`) | handler setters | 🟨 Partial (`SetLockoutClearer` done) |
| 12 | 20 × `SetAuditLogger` (see ARC-002) | handler setters | ✅ Done |
| 13 | `internal/client/service_client.go:604,1086` (`Create` 17, `Update` 19) | positional method params | ⬜ Todo |
| 14 | `internal/user/service_profile.go:198,280,433`, `service_user.go:351,558` | 9–14 positional params | ⬜ Todo |
| 15 | `internal/branding/service_branding.go:186,416,456`, `service_email_template.go:56`, `service_sms_template.go:55` | 10–11 positional params | ⬜ Todo |
| 16 | `internal/notifier/service_email_config.go:135` (13), `service_sms_config.go:117` (9), `internal/secpolicy/service_ip_restriction.go:64` (10), `internal/iam/service_{policy,role,service}.go:408,392,240` (9) | positional params | ⬜ Todo |
| 17 | `internal/federation/*`, `internal/idp/service_provider.go`, `internal/setup/service_setup_provision.go` | input structs (target) | ✅ Done |

## How to enforce going forward
- `revive` `argument-limit` (arguments: 6) and `function-result-limit` with a `new-from-rev` ratchet.
- `forbidigo` `^func \(\w+ \*\w+\) Set[A-Z]\w*\(` in `service_*.go`/`handler_*.go` (setters), and an arch test rejecting variadic interface parameters in `New*` funcs.
- Unit test per constructor: passing a deps struct with a nil security dependency returns an error.

## Related
ARC-002, ARC-003, AUN-002, ARC-013

## Re-audit 2026-11-28
Still valid (setters re-checked at `internal/app/services.go:247-513` and `internal/server/handlers.go:158-195`). One more input-shape drift: `SetStatusByUUID` has three argument orders across siblings — `(uuid, status, tenantID, actor)` in `internal/idp/service_provider.go:523`, `(uuid, tenantID, status, actor)` in `internal/client/service_client.go:1289` and `internal/iam/service_role.go:526`, and no actor at all in `internal/iam/service_api.go:343`, `service_service.go:313`, `service_policy.go:554`. The management audit row still gets the actor (the handler passes it to `logAudit`, e.g. `internal/iam/handler_api.go:291-296`), but the service and its domain events never see who made the change, unlike clients/roles/IdPs. Target: one order `(ctx, uuid, tenantID, status, actorUUID)`; add the actor where missing. Preserves current behaviour; adds attribution only.

## Fix 2026-12-04
- Row 6 done: `authn.NewLoginService` takes a `LoginServiceDeps` struct and returns an error when any collaborator is nil. Login MFA (`MFAAuthenticator`), lockout (`LockoutRepo`), persistent revocation (`TokenRevoker`), the password policy (`SecuritySettingRepo`), the JTI denylist and the session service are required; `SetMFAFactorAuthenticator`/`SetUserLockoutRepository`/`SetTokenRevoker` and the variadic JTI denylist are gone. `DB` is the one field not checked (the app wiring test builds the graph without a database). `internal/app` builds the token-revocation service first and passes it in.
- Row 7 (part): `user.dataErasureService.SetMailer`, which `internal/app` reached through an interface type assertion that would silently no-op, is now a constructor argument.
- Rows 1–5, 7 (rest), 8–16 remain: 17/15-arg constructors, `Set*` on `tenant`/`user`/`oauth`/`idp` services and handlers, the package-level type-assertion setters in `iam`/`tenant`/`authn`/`federation`, and the 9–19-parameter service methods. Each needs a deps/input struct plus edits to 30–80 test call sites per constructor; left for a per-package follow-up.
- `docs/contributing/code-structure.md` now states the constructor-injection rule with `NewLoginService` as the reference.

**Tests:** new `tests/arch/injection_test.go`: `TestNoSetterInjection` (Set* methods whose body only stores a field; 38 allow-listed, may only shrink) and `TestConstructorsTakeNoVariadicDeps` (domain `New*` with a variadic last param; 30 allow-listed). New `TestNewLoginService` (all deps set; each missing security dep errors). Ran `./internal/authn`, `./internal/user`, `./internal/app`, `./tests/arch`.

**DB:** none

## Fix 2026-12-05
Branch `arc-group-1` (with ARC-002). Row 5 started:
- `NewMFAService(MFAServiceDeps)` replaces the 13-argument positional constructor. It returns an error without its audit recorder. `SetGeoResolver` is now `MFAServiceDeps.Geo`.
- `NewDataErasureService(DataErasureServiceDeps)` replaces its positional constructor, for the same reason.
- The setter-injection allow-list is down by 1.
- The other row-5 constructors are not touched.

**Tests:** `TestNewMFAService_RequiresAnAuditRecorder`, `TestNewUserServices_RequireAnAuditRecorder`; tests/arch.

**DB:** none

## Fix 2026-12-05
Branch `arc-group-1` (with ARC-002, sixth pass).
- Row 1: `NewAccountService(AccountServiceDeps)` replaces the 18-argument positional constructor, including the variadic refresh revoker. It returns an error without `Audit` or `Sessions`.
- Row 3: `NewUserService(UserServiceDeps)` replaces the 14-argument positional constructor. Its nil-optional collaborators are documented on the struct: no event service skips integration events, no lockout clearer makes unlock unavailable, no identity unlinker makes admin unlink fail closed.
- Row 9 (part): `NewUserHandler` takes only the user service. The identity unlinker is a `UserServiceDeps` field.
- Row 11 (part): `UserHandler.SetLockoutClearer` is gone; the clearer is a `UserServiceDeps` field.
- Row 12: the last three `SetAuditLogger` setters (account, profile and user handlers) are gone, so none is left.
- Left: rows 2, 4–11 (rest) and 13–16 as listed. `NewProfileService` keeps its variadic options and now takes the recorder positionally.

**Tests:** `TestNewAccountService` (each required dep), `TestUserService_RecordsAudit` (nil recorder). `tests/arch`: setter-injection allow-list −4, variadic-constructor allow-list −2.

**DB:** none

## Fix 2026-12-06

ADR-0005 unit C, part 15 (branch `arc-c-oauth-raw-sql`), in passing: `oauth.NewOAuthSessionService` takes an `OAuthSessionServiceDeps` struct instead of six positional arguments, because it gained the authn session port. `oauth.NewOAuthAuthorizeService` gained two positional arguments (the session reader and the signup-flow finder); it stays on the positional-constructor list for unit F.
