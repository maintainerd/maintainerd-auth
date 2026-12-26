# ARC-018: Dead code — 75 unreachable functions (excluding build-tagged webui) and 9 `lint:ignore U1000` suppressions, including an unwired OIDC back-channel logout sender

| Field | Value |
|---|---|
| Status | ✅ Done |
| Type | Tech debt · Maintainability |
| Severity | Low |
| Confidence | Confirmed (`deadcode ./cmd/server`; the 6 `webui` hits are build-tag artefacts and excluded) |
| Component | `internal/{oauth,authn,branding,tenant,user,secpolicy,idp,invite,client,setup,server}`, `internal/platform/{jwt,middleware,dpop,security,cache,config,signedurl,valid,mrn,model}` |

## Summary
Superseded implementations are kept next to their replacements, and staticcheck's unused warning is silenced instead of the code being deleted. Some cases:
- the in-memory DPoP `NonceManager` and `Middleware` next to the store-backed gate;
- the `tenant.ValidateTenantAccess` family next to four live copies (ARC-005);
- branding template `Create`/`Delete` handlers that no route mounts;
- a whole `platform/model` package with no importers;
- the OP-side **back-channel logout notifier** (`NewBackchannelLogoutNotifier`, `Notify`, `deliver`). Clients can register `backchannel_logout_uri`, but nothing ever sends a logout token, which is OAU-021's root cause at the code level.

Dead code misleads readers ("this is handled") and keeps old security logic around to be copied.

## Evidence
`internal/server/grpc_interceptors.go:567-568` (also `internal/platform/middleware/jwt_middleware.go:183-184`):
```go
	//lint:ignore U1000 pre-existing; retained for future use
func int64Claim(raw any) int64 {
```
`deadcode` excerpt:
```text
oauth/service_backchannel_logout.go:51:6: unreachable func: NewBackchannelLogoutNotifier
oauth/service_backchannel_logout.go:66:37: unreachable func: backchannelLogoutNotifier.Notify
platform/dpop/nonce.go:28:6: unreachable func: NewNonceManager
tenant/service_tenant.go:482:6: unreachable func: ValidateTenantAccess
branding/handler_email_template.go:136:32: unreachable func: EmailTemplateHandler.Create
```

## Target pattern
TARGET-ARCHITECTURE R22. Code unreachable from `cmd/server` is deleted or wired. Test-only helpers live in `export_test.go`. `lint:ignore U1000` is banned.

## Checklist
| # | File | Unreachable / suppressed | Status |
|---|---|---|---|
| 1 | `internal/oauth/service_backchannel_logout.go:51,66,129,165` | entire OP back-channel logout sender (wire it per OAU-021 or delete) | ✅ Done |
| 2 | `internal/oauth/service_authorize.go:770`, `startup_signing_key.go:53`, `client_jwks.go:126` (U1000), `client_assertion_replay.go:61` (U1000), `api_audience.go:46`, the token service's `buildIDTokenParams` | 6 funcs | ✅ Done |
| 3 | `internal/platform/dpop/{middleware.go:20,61, nonce.go:28,37,52,63,79}` | in-memory nonce manager + middleware (superseded) | ✅ Done |
| 4 | `internal/platform/jwt/jwt.go:141,177,196,299,394,421,975,1238` | non-ctx variants, test resets, unused `GenerateLogoutToken` | ✅ Done |
| 5 | `internal/platform/middleware/{jwt_middleware.go:69,184(U1000),267,276, optional_auth_middleware.go:17(U1000), security_middleware.go:125, session_middleware.go:37}` | 7 funcs incl. `SessionValidationMiddleware`, `IPWhitelistMiddleware` | ✅ Done |
| 6 | `internal/platform/security/{password_policy.go:484, security.go:198,243,681,695}` | 5 funcs | ✅ Done |
| 7 | `internal/platform/{cache/cache.go:271,272,335,341, config/config.go:356, config (LoadSecretOptional), signedurl/signedurl.go:95,213, valid/date.go:14,29, mrn/mrn.go:93}` | 11 funcs | ✅ Done |
| 8 | `internal/platform/model/base.go` | whole package, 0 importers | ✅ Done |
| 9 | `internal/authn/{service_magic_link.go:421 (U1000), token_helper.go:39,46,50, validation_magic_link.go:21}` | 5 funcs | ✅ Done |
| 10 | `internal/branding/{handler_email_template.go:136,243, handler_sms_template.go:146,252, validation_email_template.go:8, validation_sms_template.go:8}` | unrouted handlers + their DTO validators | ✅ Done |
| 11 | `internal/tenant/service_tenant.go:482,493,500` | dead `ValidateTenantAccess*` copy | ✅ Done |
| 12 | `internal/user/{handler_setting.go:134, service_account.go:47 (U1000), 811 (U1000), service_profile_picture.go:105, service_user.go:2366}` | 5 items incl. `hashBackupCode`, `backupCodeLength` | ✅ Done |
| 13 | `internal/secpolicy/{lockout_policy.go:57, password_policy.go:86, validation_setting.go:50}` | 3 funcs | ✅ Done |
| 14 | `internal/idp/{deps.go:143, service_federation.go:2019}`, `internal/invite/deps.go:75`, `internal/client/validation_client.go:190` | 4 funcs | ✅ Done |
| 15 | `internal/setup/seeder/015_branding.go:41 (U1000), 425` | unused seeder branding copy (ARC-005) | ✅ Done |
| 16 | `internal/server/grpc_interceptors.go:568 (U1000)` | `int64Claim` | ✅ Done |

## How to enforce going forward
CI: `deadcode -test=false ./cmd/server` with an allow-list file that may only shrink. golangci `unused` stays on, `nolintlint` requires explanations, and a grep check fails on `lint:ignore U1000`.

## Related
OAU-021 (back-channel logout never delivered), PLT-017 (unreachable DB-backed signing-key path), ARC-005, ARC-016

## Re-audit 2026-11-28 (HYG)
Still valid (code unchanged). A grep/token scan (no whole-module `deadcode` run) found dead items the checklist above does not list:
- `internal/app/adapters_user.go:199` `userBackupCodeRepo.FindByUserIDAndCodeHash` — the interface dropped it (`internal/user/deps.go:243`, `internal/mfa/repository_mfa_backup_code.go:16` say "is gone") but the adapter still implements an unsalted code-hash lookup.
- `internal/idp/service_federated_principal.go:31` `ResolveFederatedPrincipal` — byte-identical duplicate of `ResolvePrincipal` (:23); 0 callers.
- `internal/platform/runner/key_rotation.go:25` `StartKeyRotationRunner` — only assigned to the `startKeyRotationRunner` var (`cmd/server/workers.go:21`), never invoked; `deadcode` cannot see this because the var reference counts as a use. Its comment (`key_rotation.go:21-22`, "see cmd/server/workers.go for the choice between them") is stale — no choice is made there. Also `jwt.ValidateAccessToken` (`internal/platform/jwt/token_type.go:41`) and `secpolicy.DefaultLockoutConfig` (`internal/secpolicy/lockout_policy.go:57`).
- Dead DTO types: `internal/mfa/types.go:32,48,99,184`; `internal/authn/types.go:181`; `internal/client/types.go:11`; `internal/branding/types.go:146-196` (six `LoginTemplate*DTO`, no login-template route/model/table exists); `internal/auditlog/types.go:23`; `internal/platform/security/security.go:125` `LoginAttempt`.
- Dead constants: `internal/shared/constants.go:26,38,96-101,125,129-132`; `internal/event/constants.go:7,12`; `internal/oauth/repository_oauth_authorize_request.go:85`; `internal/platform/middleware/security_middleware.go:26-27`; `internal/platform/telemetry/telemetry.go:33`; `internal/platform/security/hash.go:94`.
- The `lint:ignore` lines are tab-indented at top level and sit between the doc comment and the declaration; at `internal/user/service_account.go:809` it is pasted mid-sentence inside the doc comment (800-810).
- Never-emitted auth-event types are split out as HYG-004; frontend dead exports as HYG-006.

## Fix 2026-11-28
- Deleted every `lint:ignore U1000` item with no remaining reference: `int64Claim` in `internal/server/grpc_interceptors.go` (row 16) and `internal/platform/middleware/jwt_middleware.go`, `bearerOrCookieToken` (`optional_auth_middleware.go`), `hashBackupCode` and `backupCodeLength` (`internal/user/service_account.go`, row 12), `resetClientJWKSCache` (`internal/oauth/client_jwks.go`) and `clientAssertionReplayGuard.reset` (`client_assertion_replay.go`) — both "test-only" helpers no test calls (row 2).
- Deleted `internal/platform/model` (row 8, zero importers) and its rows in `docs/contributing/testing.md` and `architecture.md`.
- Kept: `magicLinkService.generateTokenResponse` (U1000, but a same-named method on the register service is live — needs a closer look), `defaultBrandingMetadata` in `015_branding.go` (row 15, tied to ARC-005). `internal/platform/runner/key_rotation.go` and `internal/app/issuer_allowlist.go` are already gone at HEAD `825d48dc`.
- Verified: `go vet` + `go test -p 1 -count=1` on `./internal/server`, `./internal/platform/middleware`, `./internal/user`, `./internal/oauth` → ok. No behaviour change, so no new test.
- Open: rows 1, 3–7, 9–11, 13–14 and the re-audit additions; the CI `deadcode` gate.

## Fix 2026-11-28
Commit fcfc68d7. Deleted, each with no caller:
- `authn.magicLinkService.generateTokenResponse` (the last `lint:ignore U1000` in authn), plus `generateTokenSet` and `generateTokenSetWithContext`. Their only test was removed; `generateTokenSetWithAuthContext` tests cover the path.
- `app.userBackupCodeRepo.FindByUserIDAndCodeHash` (the unsalted lookup).
- `secpolicy.DefaultLockoutConfig`.
- `client.ClientRoleRepository.ResolvePermissions`.
- The authn test mock's dead `EffectivePermissionNames`.
Kept: the tenant `ValidateTenantAccess*` copy (row 11). It is dead in production, but `isolation_test.go` pins the rule through it, so deleting it goes with ARC-005's convergence. No behaviour change.

Rows 1 (already wired at HEAD: the back-channel logout notifier is reachable through `userSvc.SetLogoutNotifier`; `deadcode` no longer lists it), 3, 9, 10, 11, 12 (except `ValidateProfileURL`), 13, 14 (except the `TableName` methods), 16 → ✅ Done. `deadcode ./cmd/server` (webui excluded): 81 → 35.

## Fix 2026-12-26
Deleted, each used by its own test only: `event.IntegrationEvent.SetTraceInfo` (`Emit` fills the trace), `idp.DecryptedProviderClientSecret` (it returned the raw ciphertext when a secret could not be decrypted; the strict variant stays), `idp.ResolveFederatedPrincipal` (a copy of `ResolvePrincipal`), `oauth.findClientByIdentifier` and `security.IsDisallowedOutboundIP`. Row 15 was done with ARC-005.

What `tests/arch` still lists as unreachable stays on purpose: helpers that tests of other packages call (a fake clock, key resets, token builders), methods a library calls (`TableName`, JSON), and `internal/webui`, which is behind a build tag. The list may only shrink, so new dead code fails CI. No behaviour change.
