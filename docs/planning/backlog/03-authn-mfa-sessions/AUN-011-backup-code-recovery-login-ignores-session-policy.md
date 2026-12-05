# AUN-011: Backup-code recovery mints a session that ignores the tenant's session policy and records no acr/amr or auth event

| Field | Value |
|---|---|
| Status | ✅ Done |
| Type | Bug · Security |
| Severity | Medium |
| Confidence | Confirmed (traced in code) |
| Mode | Both |
| Component | `internal/user/service_account.go`, `internal/user/handler_account.go`, `internal/authn/service_session.go` |
| Standard | OWASP ASVS v4 V3.3.1–V3.3.4 (session timeouts), V7.1.3 / V7.2.1 (log security-relevant auth events); OIDC Core §2 (`amr`/`acr`) |

## Summary
`POST /recovery/backup-code` authenticates with password + one backup code and issues a full token set. Unlike every other login path it calls the bare `SessionCreator.CreateSession`, which applies the hardcoded default session policy instead of the tenant's, and passes no `SessionAttributes` — so the session row records `acr = "1"` and an empty `amr`, and the minted access/ID tokens carry no `acr`/`amr` claims at all. The flow also writes no `authevent` record, so the single most sensitive recovery action in the product is absent from the authentication audit stream.

## Evidence

Session creation uses the 4-argument interface — `internal/user/service_account.go:969`
```go
	sessionUUID, sessErr := s.sessionCreator.CreateSession(
		ctx, user.UserID, accountClientTenantID(client),
		middleware.ClientIPFromContext(ctx), middleware.UserAgentFromContext(ctx),
	)
```
which hardcodes the defaults and empty attributes — `internal/authn/service_session.go:176`
```go
func (s *sessionService) CreateSession(ctx context.Context, userID, tenantID int64, ipAddress, userAgent string) (*UserSession, error) {
	return s.CreateSessionWithPolicy(ctx, userID, tenantID, ipAddress, userAgent, defaultEffectiveSessionPolicy(), SessionAttributes{})
}
```
with `acr` defaulting to `"1"` for the empty attrs (`service_session.go:202`).

Every other login path passes the tenant policy and real attributes:
- password login — `internal/authn/service_login.go:1076` + `:1089` (`AMR`, `ACR`, `IdentityProviderID`, `ClientID`)
- SMS login — `internal/authn/service_sms_login.go:307` + `:314`
- registration — `internal/authn/service_register.go:827` + `:843`

The minted tokens carry no auth context — `internal/user/service_account.go:1079`
```go
	accessToken, err := accountGenerateAccessTokenWithOptionsContext(
		ctx, sub, shared.DefaultTokenScope, jwt.TokenIssuerPtr(client.Domain),
		*client.Identifier, *client.Identifier, accountTokenRealm(client),
		&jwt.AccessTokenOptions{SessionID: sessionID},
	)
```
and `acr`/`amr` are only stamped when the options carry them (`internal/platform/jwt/jwt.go:509`,`:512`). The ID token is generated with `params = nil` (`service_account.go:1100`).

Audit: `VerifyBackupCode` makes no `authEventService.Log` call anywhere in `service_account.go:848-979`. The handler writes one *management* audit row with `tenantID = 0` and a nil actor — `internal/user/handler_account.go:444`
```go
	h.logAudit(r, 0, nil, "account.verify_backup_code", "account", "", nil, string(changesJSONVBC), "success")
```
Failures record nothing at all. Compare the password login path, which logs `AuthEventTypeLoginSuccess`/`LoginFail` with tenant, actor, IP and user agent (`internal/authn/service_login.go:387`, `:973`).

Also note `accountTokenRealm` (`service_account.go:1133`) prefers the IdP identifier while `authn.authnTokenRealm` (`internal/authn/token_helper.go:63`) deliberately moved to the tenant name — the comment there explains that the drift broke refresh after the first rotation. The recovery path still uses the old rule, so a recovery-issued refresh token may resolve a different realm than a login-issued one.

## Impact / failure scenario
- A recovery session ignores the tenant's `idle_timeout_minutes`, `absolute_timeout_hours` and `max_concurrent_sessions`, so an account recovered after a suspected compromise gets the *loosest* session in the system rather than the tightest, and the concurrent-session cap is not enforced for it.
- With no `acr`/`amr`, relying parties cannot tell a recovery login from any other, and the session row cannot be distinguished during an incident review.
- With no auth event, "account recovered with a backup code" — the classic post-compromise attacker action — leaves no trace in the authentication log that tenant admins actually read; only a tenant-0 management-audit row with no actor.
- The realm mismatch is a latent refresh-rotation failure for recovery-issued tokens.

## Root cause
The recovery flow lives in `internal/user` and was wired to the narrowest session interface available there, rather than to the policy-aware `CreateSessionWithPolicy` the authn package uses; the audit hook was never added because the handler's management-audit line looked like coverage.

## Recommended fix
- Widen the `SessionCreator` interface used by `accountService` to accept the effective session policy and `SessionAttributes`, and pass `ACR = "2"`, `AMR = ["pwd","mfa"]` (password + recovery code is genuinely two factors), the client id and the connected system IdP id.
- Resolve and apply the tenant's effective session policy (and enforce the concurrent limit) exactly as `authn.generateTokenResponseWithAuth` does.
- Stamp the same `acr`/`amr` onto the minted access and ID tokens.
- Emit an `authevent` record on both success and failure, with tenant, actor, IP and user agent, using a dedicated recovery event type; fix the handler's management-audit row to carry the real tenant and actor.
- Align `accountTokenRealm` with `authn.authnTokenRealm`.

## Acceptance criteria
- [ ] A recovery login creates a session whose idle/absolute timeouts come from the tenant policy and which counts against `max_concurrent_sessions`.
- [ ] The session row and the issued tokens carry `acr=2` and a recovery-specific `amr`.
- [ ] Success and failure both produce an `authevent` row with the correct tenant and actor.
- [ ] A refresh token issued by recovery rotates successfully (same realm as a login-issued one).

## Tests to add
- `internal/user/service_account_recovery_test.go`: asserts the policy-aware creator is called with the tenant policy and the expected attributes.
- `internal/user/service_account_recovery_test.go`: success and failure each emit one auth event.
- `internal/user/service_account_recovery_test.go`: the minted access token carries `acr`/`amr`.

## Related
- Area 02 (OAuth) owns refresh rotation and the realm contract.
- AUN-001 — `acr` correctness across login paths is the same class of problem.

## Fix 2026-11-28 (sweep)
- `POST /recovery/backup-code` still verifies password + one backup code in `internal/user` (`VerifyBackupCode`), then hands issuance to the login path: new `authn.LoginService.IssueRecoveryCodeSession` (resolves the client, loads the user, calls `generateTokenResponseWithAuth` with amr `pwd,mfa` and acr `2`). So the recovery session gets the tenant session policy and concurrent-session limit, the session row and the access/ID tokens carry acr 2 / amr, and the token realm is the login realm (`authnTokenRealm`), which removes the refresh-realm drift.
- `user.SessionCreator` → `user.RecoveryLoginIssuer` (adapter `recoveryLoginAdapter` in `internal/app/adapters_user_sessions.go`). The user package's own token minting for recovery (`generateTokenResponse`, the `accountGenerate*` vars, the `AccessTokenMinter` dependency of `NewAccountService`) is deleted; its two tests went with it.
- Auth events: success and failure are logged as `authn_login_success` / `authn_login_fail` with tenant, actor, IP, user agent and the description "Recovery login with a backup code". Choice: the standard login event types (OWASP vocabulary, as Keycloak logs LOGIN with the method) instead of a new event type, so console filters and webhooks see it without a new type.
- Not changed: the handler's management-audit row (`account.verify_backup_code`, tenant 0, no actor); the auth event now carries tenant and actor.
- After rebasing onto main's ARC-022 change (`ae4c9cd0`, recovery tokens carry the standard tenant realm), that realm now comes from authn's mint (`authnTokenRealm` = `jwt.TokenRealm(tenant name, tenant id)`), so main's user-package realm code and its tests went with the deleted mint; main's `Client.Tenant` preload is kept.
- Tests: `TestIssueRecoveryCodeSession_UsesTenantPolicyAndACR2` (authn; also asserts the standard realm), `TestAccountService_VerifyBackupCode_IssuesThroughLoginAndLogsEvent` (user; the event assertions fail on the old code, which logged nothing).
