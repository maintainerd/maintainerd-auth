# ARC-005: The same rule or helper is implemented in several packages, and the copies have already drifted

| Field | Value |
|---|---|
| Status | ✅ Done |
| Type | Consistency · Security-relevant design · Tech debt |
| Severity | High |
| Confidence | Confirmed |
| Component | `internal/{client,iam,idp,tenant,user,authn,mfa,secpolicy,setup,shared,server,oauth,authevent}`, `internal/platform/{security,middleware,email,sms}` |

## Summary
Security predicates and small helpers are copy-pasted rather than shared. The copies are no longer identical:
- The tenant-isolation check `ValidateTenantAccess` exists five times with different error kinds. The `tenant` copy returns 400 `Validation` for a nil actor where the others return 401 `Unauthorized`, and that copy is now dead code.
- There are two `DefaultPasswordPolicy` functions with different baselines (8 chars + composition rules vs 12 chars, NIST-style, breach check on).
- The JWT claim helpers in middleware and the gRPC server disagree on `json.Number`.
- Branding theme defaults exist twice, and the seeder copy has diverged and is unused.

The code admits the pattern: "These aliases exist in FOUR places … and two of them used to disagree about precedence." Every fix has to be applied N times, and history shows it is not.

## Evidence
`internal/client/service_client.go:2662-2667` vs `internal/tenant/service_tenant.go:482-487`:
```go
func ValidateTenantAccess(actor *User, target *Tenant) error {          // client (also iam, idp, user)
	if actor == nil {
		return apperror.NewUnauthorized("actor user not found")
func ValidateTenantAccess(actor AccessActor, targetTenant *Tenant) error { // tenant (unreachable)
	if actor == nil {
		return apperror.NewValidation("actor user is nil")
```
`internal/platform/security/password_policy.go:43-52` vs `internal/secpolicy/password_policy.go:95-110`:
```go
func DefaultPasswordPolicy() PasswordPolicy { return PasswordPolicy{ MinLength: 8, … RequireSpecial: true, …
// DefaultPasswordPolicy is the shipped tenant baseline (12 chars, no composition
// rules, breach check on, no forced rotation) — the NIST 800-63B-aligned posture.
func DefaultPasswordPolicy() security.PasswordPolicy {
```
`internal/platform/middleware/jwt_middleware.go:184-198` handles `json.Number`, while `internal/server/grpc_interceptors.go:567-577` does not and carries `//lint:ignore U1000`. `internal/secpolicy/password_policy.go:123-126` holds the "FOUR places" comment.

## Target pattern
TARGET-ARCHITECTURE R18. Each rule has exactly one definition in the package that owns the concept. Other packages consume it through the port in `deps.go` or by importing a platform helper:
- tenant access → one predicate in `tenant`, exposed through a kernel port;
- claim parsing → `platform/jwt` (or a `platform/claims` package);
- password baseline → `secpolicy` only, with `platform/security` taking the policy as a parameter and having no default;
- branding defaults → `branding`;
- gRPC paging/UUID helpers → one gRPC helper package.

## Checklist
| # | Rule / helper | Copies (file:line) | Drift | Status |
|---|---|---|---|---|
| 1 | `ValidateTenantAccess` | `internal/client/service_client.go:2662`, `internal/iam/service_role.go:1056`, `internal/idp/deps.go:247`, `internal/user/service_user.go:2309`, `internal/tenant/service_tenant.go:482` (+`ValidateTenantAccessByID` `:493`) | error kinds differ; tenant copy dead; idp copy lives in `deps.go` | ⬜ Todo |
| 2 | Caller/actor tenant boundary | `internal/iam/grpc_helpers.go:95`, `internal/client/handler_client_grpc.go:600`, `internal/tenant/handler_tenant_grpc.go:67`, `internal/user/handler_profile.go:41`, `internal/user/service_user.go:2300` (`userHasTenantAccess`) | 5 shapes | ✅ Done |
| 3 | `DefaultPasswordPolicy` | `internal/platform/security/password_policy.go:43`, `internal/secpolicy/password_policy.go:99` | 8 + composition vs 12 + HIBP | ⬜ Todo |
| 4 | Password-config key aliases | defaults map, DTO tags, `internal/secpolicy/password_policy.go:127`, `security.MergePasswordPolicy` | admitted drift | ✅ Done |
| 5 | `int64Claim` / `stringSliceClaim` / `stringClaim` | `internal/platform/middleware/jwt_middleware.go:184,202`, `internal/server/grpc_interceptors.go:568,580,585`, `internal/authn/service_refresh.go:390`, `internal/idp/service_federation.go:1985` | `json.Number` handled in one copy only | ⬜ Todo |
| 6 | Branding theme defaults (`SystemBrandingThemeDefaults`, `mustBrandingMetadata`, `componentTheme`, `switchTheme`, `badgeThemes`) | `internal/shared/branding_theme_defaults.go:15,251,347,359,366`, `internal/setup/seeder/015_branding.go:425,253,356,368,375` | seeder copy diverged (e.g. lacks `topPanelSearchTrigger`) and is unreachable | ⬜ Todo |
| 7 | `UserActor` / `ServiceActor` | `internal/client/service_client.go:149,154`, `internal/iam/service_role.go:97,102` | — | ✅ Done |
| 8 | `validateUsernameCharset` | `internal/authn/validation_register.go:99`, `internal/user/validation_account.go:50` | — | ⬜ Todo |
| 9 | `isRedeemableBackupCodeHash` (+ dead `hashBackupCode`) | `internal/mfa/service_mfa.go:563`, `internal/user/service_account.go:823,811` | — | ⬜ Todo |
| 10 | `coalesceAuthEventService` | `internal/client/foundation.go:18`, `internal/iam/foundation.go:22`, `internal/user/foundation.go:17` | — | ⬜ Todo |
| 11 | `grpcPagination` / `grpcPageProto` / UUID parsers | `internal/client/handler_client_grpc.go:705,723,738`, `internal/user/handler_user_grpc.go:348,380,395`, `internal/tenant/handler_tenant_grpc.go:433`, `internal/federation/…_grpc.go:180`, `internal/iam/grpc_helpers.go` (`iamParseUUID`) | 5 UUID parsers with different messages | ⬜ Todo |
| 12 | `toTenantServiceDataResult` / `toRoleServiceDataResult` / `toPermissionServiceDataResult` / `ToClientServiceDataResult` | `internal/idp/deps.go:268`, `internal/tenant/service_tenant.go:456`, `internal/user/service_user.go:2330,2350,2366`, `internal/iam/service_role.go:1029`, `internal/iam/service_permission.go:467`, `internal/client/deps.go:197`, `internal/client/service_client.go:2097` | — | ✅ Done |
| 13 | `clientTenantID` | `internal/authn/service_security_policy.go:54`, `internal/oauth/service_connections.go:143` | — | ✅ Done |
| 14 | `stringValue` / `boolValue` / `intValue` / `mapFromJSON` / `optionalStr(ing)` | `internal/authevent/audit_config.go:70,83,109`, `internal/secpolicy/validation_setting.go:604,620,625`, `internal/user/handler_profile_grpc.go:242`, `internal/client/handler_client.go:1352`, `internal/idp/service_federation.go:1951`, `internal/secpolicy/password_policy.go:112`, `internal/client/handler_client_grpc.go:716`, `internal/user/handler_user_grpc.go:359`, `internal/setup/handler_setup_grpc.go:161`, `internal/tenant/handler_tenant_grpc.go:524` | — | ✅ Done |
| 15 | `validateDateFormat` | `internal/setup/validation_setup.go:217`, `internal/user/validation_profile.go:33` | — | ⬜ Todo |
| 16 | `publicAuthSurface` route helper | `internal/authn/routes.go:12`, `internal/invite/routes.go:46` | — | ⬜ Todo |
| 17 | Email/SMS provider factory + template cache (`NewProviderFromDB`, `RenderTemplate`, `InvalidateTemplateCache`) | `internal/platform/email/{factory.go:15,template.go:41,117}`, `internal/platform/sms/{factory.go:13,template.go:31,85}` | parallel copies incl. system-tenant fallback | ✅ Done |
| 18 | `writeJSON` | `internal/platform/response/response.go:142`, `internal/server/health.go:83` | — | ⬜ Todo |
| 19 | Per-handler `logAudit` | 19 files (see ARC-002) | — | ✅ Done |

## How to enforce going forward
- golangci `dupl` (threshold ~100 tokens) on non-test code.
- `tests/arch/predicates_test.go`: a deny-list of names that may be defined at most once repo-wide (`ValidateTenantAccess`, `DefaultPasswordPolicy`, `*Claim`, `UserActor`, `grpcPagination`, …).
- PR template line: "If you fixed a guard, did you grep for its siblings?"

## Related
AUN-002 (mfa fixed the throttle bug, authn did not), AUN-001, IAM-001, IDP-002, ARC-001, ARC-004, ARC-018

## Re-audit 2026-11-28
Still valid; `ValidateTenantAccess` copies re-checked at `iam/service_role.go:1056`, `client/service_client.go:2662`, `tenant/service_tenant.go:482`, `user/service_user.go:2309`, `idp/deps.go:247`, and both `DefaultPasswordPolicy` at `platform/security/password_policy.go:43` / `secpolicy/password_policy.go:99`.

Missing from the checklist: the biggest copied rule is **"which permissions does this principal hold"**. It exists six ways, with different filters:

| Copy | Filters |
|---|---|
| `internal/server/adapters_middleware.go:126-197` (`toAuthUser` + `statusGrants`) — the per-request set `PermissionMiddleware` checks | Go loop; **empty status grants** |
| `internal/app/adapters_iam.go:50-63` and identical `internal/user/repository_user.go:255-268` (`EffectivePermissionNames`) | SQL; role + permission `deleted_at IS NULL AND status = 'active'` |
| `internal/app/adapters_oauth_client_perms.go:20-98` (machine clients; in-flight edit adds the audience join) | SQL; active + not deleted |
| `internal/app/adapters_idp.go:292-298`, `internal/app/adapters_authn_invite.go:90-95` (role → permission names, elevated-permission guard) | SQL; `deleted_at` only, no status filter |
| `internal/client/repository_client_role.go:60-68` (`ResolvePermissions`) | no filter at all; no caller (dead) |

The in-flight comment at `adapters_oauth_client_perms.go:30-35` says one copy "did not" filter while the siblings did, so this one has already drifted once. IAM-026 covers only the Go `statusGrants` copy. Target: one iam-owned resolver (`ForUser(userID, tenantID)`, `ForClient(clientID, audience)`, `NamesForRole(roleID)`) with one filter set. The idp/invite guard intentionally also counts inactive permissions (it is stricter); keep that behaviour by giving it an explicit `includeInactive` option rather than a separate query.

## Fix 2026-11-28
Branch commit 17d78dc4. `internal/app/adapters_iam.go` `iamUserRepo.EffectivePermissionNames` was a line-for-line copy of `user.userRepository.EffectivePermissionNames`. It now delegates to the user repository, following `WithTx`, so the iam and user escalation guards read one query. The SQL is identical, so behaviour does not change. Test: `TestIAMUserRepo_EffectivePermissionNamesIsTheUserRepositorys`. Left: the request-time Go loops (`server/adapters_middleware.go`, `app/adapters_oauth.go`; both already use `shared.StatusGrants`), the machine-client SQL (`adapters_oauth_client_perms.go`), the idp/invite role→names guard (deliberately counts inactive grants), the dead `client/repository_client_role.go` `ResolvePermissions`, and every other row in the checklist.

## Fix 2026-11-28
- Commit 86a78fd6: the containment rule compares permission rows in all four guards (see IAM-003).
- Commit e90dff8d: one gRPC tenant-boundary rule (see ARC-001).
- Commit fcfc68d7: deleted the dead `client.ClientRoleRepository.ResolvePermissions` (no caller, no status filter).
- Still a copy: `client.grantAuthorityRepository.ActorPermissions` repeats `user.userRepository.EffectivePermissions` (same filters). It is built inside `NewClientService`, so folding it needs constructor injection (ARC-012).

## Fix 2026-12-05
Commit 050c137b. Rows 1, 3 and the claim-array half of row 5 were done before; row 11 (gRPC paging/UUID) was done by ARC-006 in this batch (`platform/grpcutil`). This pass:
- Row 5 (rest): `middleware.StringClaim` replaces `server.stringClaim`, `authn.stringClaim` and `middleware.stringClaimValue` (same `.(string)` semantics). `idp.stringClaim` stays: it reads UPSTREAM IdP claims and deliberately stringifies `json.Number`.
- Row 6: the seeder's exported `SystemBrandingThemeDefaults`/`SystemBrandingThemeDefault` re-wrap (no caller) is deleted; `branding.SystemBrandingThemeDefaults` is the one palette.
- Row 8: `valid.UsernameCharset` (new `platform/valid/username.go`) replaces the authn and user copies of `validateUsernameCharset` (registration, rename and user create/update).
- Row 9: `security.IsBcryptHash` replaces the mfa and user copies of `isRedeemableBackupCodeHash`.
- Row 10: `authevent.OrNoop` replaces the client, iam and user copies of `coalesceAuthEventService`.
- Row 15: already one copy (`user/validation_profile.go`).
- Row 16: invite's `publicAuthSurface` was a pass-through that marked nothing (authn's context key is private); deleted. Route golden: only `GET /api/v1/invite` loses the no-op `publicAuthSurface` entry; no guard changed.
- Row 18: `response.JSON` replaces `server.writeJSON`. **Behaviour change:** `/health`, `/healthz`, `/ready`, `/readyz`, `/livez` now carry `Cache-Control: no-store` / `Pragma: no-cache` like every other JSON answer. Pinned by `TestHealthProbesUseTheSharedJSONWriter`.
- Left, and why: rows 7, 13 and the `ValidateTenantAccess` adapters are typed per domain (each domain owns its `User`/`Tenant`/`Client` structs), so folding them needs a kernel type; row 2 (boundary shapes) is one rule now (ARC-006 notes) applied from three places; row 4 (password key aliases), row 12 (`to*ServiceDataResult` mappers), row 14 (non-gRPC value helpers), row 17 (email/SMS factory+template cache, tied to ARC-003 row 17), row 19 (per-handler `logAudit`, ARC-002), and the permission-resolver copies need larger moves.

**Tests:** new `tests/arch` rule `TestSharedRulesDefinedOnce` (18 watched names may have one package-level definition under `internal/`; 4 typed-adapter entries allowed, may only shrink). `TestCommentBlocksStayShort` allow-list shrank by `internal/user/validation_account.go`. Unit: platform/valid, platform/security, platform/middleware, platform/response, authevent, invite, setup, setup/seeder, mfa, client, iam, user, authn, server, tests/arch.

**DB:** none

## Fix 2026-12-26
- **Email rendering (a copy this ticket missed, and a live bug).** Password reset, magic link, email verification and invite each rendered their own templates, so the PLT-024 fix in `email.RenderTemplate` never reached them: the link in the plain-text part was HTML-escaped and failed verification. `branding.RenderEmail` (own template, then the system tenant's) and `email.Render` are the one path now. Invites also set the logo like the others. `tests/arch` refuses `html/template` in any other package that sends mail.
- Row 2: one resolver, `grpcutil.ResolveTenant`, called by each gRPC handler.
- Row 4: the short password keys are deleted, not merged. The settings API refuses them and v0.2.0 needs a fresh database, so none can be stored. `security.PasswordPolicy` uses the schema's key names; a test compares the two sets.
- Row 7: `shared.MutationActor`; `ClientActor` and `RoleActor` are aliases of it.
- Row 12: not copies of a rule. Each mapper fills its own domain's type.
- Row 13: `clients.tenant_id` is NOT NULL, so the provider fallbacks (which had drifted) are gone; what is left reads one field.
- Row 14: `ptr.Deref`, `jsonutil.JSONToMap` and `jsonutil.Int/Bool/String/Strings`. `authevent` keeps its own readers: they take a fallback and accept numbers and booleans as text.
- Row 17: `platform/templatecache` serves both channels. The provider factories stay apart: only SMS has a daily budget and several providers.
- Row 19: no copy left (ARC-002).
- Permission resolvers: one per principal (user: `userRepository.EffectivePermissions`; client: the client domain); the request path filters with `shared.StatusGrants`.
- `RenderTemplate` takes the request context, which removes ten lint exceptions (489 to 479).

**Tests:** `TestEmailLinks_PlainTextLinkVerifies`, `TestSendInviteEmail_LogoAndPlainLink` (both fail with the old rendering), `TestPasswordPolicyKeysAreTheSchemaKeys`, `TestCache`. The browser suite's mail helper resolved `&amp;` in the plain part too, which hid the bug; it now does so in the HTML part only.
