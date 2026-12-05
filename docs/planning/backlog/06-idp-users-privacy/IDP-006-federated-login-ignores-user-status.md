# IDP-006: Federated sign-in never checks `users.status` — suspended, inactive and pending accounts still receive full token sets

| Field | Value |
|---|---|
| Status | ✅ Done |
| Type | Security |
| Severity | High |
| Confidence | Confirmed (re-audit 2026-11-28: all paths incl. broker traced in code, not run) |
| Mode | Both |
| Component | `internal/idp/service_federation.go` (`ExchangeExternalToken`, `ExchangeOAuth2Code`, `ResolveBrokerUser`, `generateTokens`), `internal/idp/service_saml.go` (`HandleSAMLResponse`) |
| Standard | OWASP ASVS V2.1/V3.3 (account lifecycle / deactivation must be enforced at authentication); NIST SP 800-63B §6.1.4 |

## Summary
Every first-party credential path refuses a non-active user, and the codebase documents that invariant. None of the federation paths do: once an external identity resolves to an existing user, the user row is loaded and tokens are minted without looking at `Status`. An administrator who suspends (offboards) a user who also has a Google/Entra/SAML identity has not actually blocked them — the user signs in through the IdP and receives an access token, ID token and refresh token. Maintainerd's own APIs reject the token later (request-path `isAuthenticatable`), but downstream resource servers that validate maintainerd JWTs offline accept it for its full lifetime.

## Evidence
Existing-user branches load the user and proceed with no status check:
- `internal/idp/service_federation.go:415-420` (`/federation/token`) → `generateTokens` at `:487`
- `internal/idp/service_federation.go:618-623` (`/federation/oauth2/callback`) → `generateTokens` at `:650`
- `internal/idp/service_saml.go:205-209` (SAML ACS) → `generateTokens` at `:243`, stored for `/federation/saml/exchange`
- `internal/idp/service_federation.go:1257-1262` (broker) → `createBrokerSession` at `:1322` → authorization code issued by `internal/oauth/service_broker.go:428`
```go
if existing != nil {
	user, err = txUserRepo.FindByID(existing.UserID)
	if err != nil || user == nil { ... }
	_ = s.refreshMetadata(tx, existing, meta)
}
```
`grep` for `Status` in these files shows only IdP status checks (`idp.Status != "active"`), never `user.Status`. `generateTokens` (`service_federation.go:1823-1920`) has no gate either.

The invariant the rest of the system relies on:
- `internal/authn/service_login.go:332` — `if user.Status != shared.StatusActive { ... }`
- `internal/authn/service_refresh.go:99` — refresh refuses non-active users.
- `internal/user/service_user.go:2160-2169` — "Every login path already refuses a non-active user … so requiring 'active' here only closes the window". Federation is a login path that does not.

The `idp.User` projection (`internal/idp/deps.go:58-74`) carries `Status`, so the data is available.

## Impact / failure scenario
- Offboarding/suspension is advisory for any user with a linked external identity: they mint fresh JWTs accepted by every downstream API that validates signatures locally (the common resource-server pattern), and by the broker flow's downstream apps.
- `pending` users (unverified / not yet completed) bypass completion gates by signing in with an IdP.

## Root cause
Status enforcement was added per credential path in `internal/authn` and on the request path in `internal/user`, but the federation package mints tokens through its own `generateTokens` and was never brought under the same rule.

## Recommended fix
1. Add a single `assertUserCanAuthenticate(user)` in `internal/idp` (active only; map `pending`/`inactive`/`suspended` to the same generic Unauthorized the password path uses) and call it in all four existing-user branches **before** `refreshMetadata`, session creation or token minting, and in `resolveFederatedPrincipal` (avoids JIT/metadata writes for suspended users even though Mode B is later gated).
2. Make `generateTokens` and `createBrokerSession` refuse a non-active user as a second line of defense.
3. Have the OAuth code exchange re-check status (Area 02) so a code issued just before suspension cannot be redeemed.
4. Emit an auth event (`login_blocked_inactive_user`) for visibility.

## Acceptance criteria
- [ ] A suspended / inactive / pending user with a linked external identity gets 401 from `/federation/token`, `/federation/oauth2/callback`, SAML ACS, and no authorization code from the broker.
- [ ] No session row or metadata write is created for such attempts.
- [ ] The comment in `service_user.go:2160-2169` remains true.

## Tests to add
- One sub-test per flow in `service_federation_test.go` / `service_saml_test.go`: existing identity → user with `Status=suspended` → Unauthorized, `generateTokens`/session never called.
- `ResolveBrokerUser` with suspended user → error, no session.
- `ResolvePrincipal` with suspended user → error, no `refreshMetadata`.

## Related
- OAU-005 (area 02) — independently traces that the token endpoint mints credentials without a user-status check, which is why the broker path here is affected.
- IDP-001 (same existing-user branch).
- Area 02 (OAuth flows) — status re-check at the token endpoint.
- Area 03 (authn/sessions) — the status invariant for first-party paths.

## Re-audit 2026-11-28
Re-checked the broker part. `ResolveBrokerUser` loads the user without a status check (`internal/idp/service_federation.go:1257-1262`); `issueAuthorizationCode` does not check it (`internal/oauth/service_authorize.go:934-958`); code redemption only loads the user (`internal/oauth/service_token.go:289-294`). So a suspended user completing `/authorize?idp_hint=…` gets tokens. Our own APIs still reject them per request (`internal/platform/middleware/user_middleware.go:150-156`), but external RPs that validate the JWT offline accept them until expiry. Note the idp `User` projection has no `DeletedAt` (`internal/idp/deps.go:58-74`); admin delete hard-deletes identities (`internal/user/service_user.go:1065`), so soft-deleted users are not reachable through the identity lookup — the gap is status, not deletion.

## Fix 2026-11-28
**Changed.** `assertUserCanAuthenticate` (`internal/idp/service_federation.go`) returns 401 "account is not active" (the password path's message) unless `users.status = active`. It runs in every existing-user branch before `refreshMetadata`, before any session and before any token:
- `ExchangeExternalToken`, `ExchangeOAuth2Code`, `HandleSAMLResponse`;
- `ResolveBrokerUser` (so no broker session and no authorization code; the broker maps it to `access_denied`);
- `resolveFederatedPrincipal` (Mode B);
- the concurrent-create fallback `resolveExistingUserIdentity`.

JIT-created users are created active. SAML/OIDC logout still resolves suspended users, so their sessions can be ended.

**Not done.** Recommendation 3 (status re-check at the OAuth code redemption, Area 02 / OAU-005) and the optional auth event.

**Test** (fails without the fix): `TestFederationService_NonActiveUserIsRefused`, with one sub-test each for token exchange, OAuth2 callback, broker, Mode B and the concurrent-create fallback. It also checks that the transaction rolls back with no metadata update. There is no SAML ACS service harness, so the SAML branch has the same one-line guard but no test.
