# TOK-020: A third-party app's access tokens stop working at maintainerd when the user's login-page session goes idle, and refreshing does not help

| Field | Value |
|---|---|
| Status | ✅ Done |
| Type | Bug |
| Severity | High |
| Confidence | Confirmed for the code path (traced). Likely as a main cause of the owner's "external app tokens rejected" report: it needs the app to call a maintainerd-protected route (for example `/oauth/userinfo`) more than the idle timeout after the user last touched a first-party surface. Open question for the owner: should a third-party app's tokens follow the login page's idle timer at all? To confirm at runtime: log in to an external app through the identity app, wait 31 minutes without opening any first-party page, call `GET /api/v1/oauth/userinfo` with the app's access token. Expect 401 `session has expired due to inactivity`. Then refresh at `/oauth/token` (succeeds) and call `/oauth/userinfo` again with the new token (still 401). |
| Mode | Both |
| Component | `internal/oauth/service_authorize.go` (`callerSessionUUID`), `internal/oauth/service_token.go` (`generateTokens`, refresh grant), `internal/platform/middleware/session_middleware.go`, `internal/authn/service_session.go` (`ValidateAndTouch`) |
| Standard | OIDC Core §2 (`sid`), OIDC Session Management / Back-Channel Logout (RP sessions are separate from the OP session), RFC 6749 §6 (refresh) |
| Found | Re-audit 2026-11-28 |

## Summary
When a user signs in to an external app, the authorization code, the access tokens and the refresh token all carry the `sid` of the user's **identity-app browser session**. Every maintainerd-protected route checks that session on each request, including its **idle** timer (30 minutes by default) taken from the identity app's policy. A first-party app on the same host keeps that session alive because it calls maintainerd all the time. An external app mostly calls its own API, which checks the token through JWKS or an SDK and never touches the session. After 30 idle minutes maintainerd revokes the session, and from then on every maintainerd route rejects the app's tokens. The refresh grant does not check the session, so it keeps issuing new access tokens that carry the same dead `sid` and are rejected too. JWKS verifiers and introspection still call the tokens valid. The app only recovers when the user logs in again.

## Evidence
1. The code is bound to the identity-app session: `internal/oauth/service_authorize.go:913-923` (`callerSessionUUID` reads `sid` from the caller's identity token), stored at `:727` and `:957`.
2. That `sid` goes into every OAuth access token and onto the refresh token: `internal/oauth/service_token.go:1006-1011` (`accessTokenOpts.SessionID`), `:1082` (refresh row), reused on refresh at `:507` and `:534`.
3. The session's idle timeout comes from the policy of the client that logged the user in (the identity app), not the external client: `internal/authn/service_session.go:207-220`; default 1800 s (`internal/platform/database/migration/047_create_user_sessions_table.go:20`).
4. Every protected route checks it: `/oauth/userinfo` is behind `JWTAuthMiddleware` + `UserContextMiddleware` (`internal/oauth/routes.go:82-91`); `UserContextMiddleware` calls `ValidateSessionFromRequest` (`internal/platform/middleware/user_middleware.go:95-97,128-131`) → `ValidateAndTouch`, which revokes the session once idle (`internal/authn/service_session.go:313-317`). A token with no `sid` is refused outright (`session_middleware.go:79-94`).
5. The refresh grant (`internal/oauth/service_token.go:360-510`) never reads `user_sessions`, so it succeeds and re-issues tokens with the revoked `sid`.
6. Other checkers disagree: introspection returns `active: true` without a session check (`service_token.go:802-850`); JWKS verifiers cannot see sessions at all.

## Impact / failure scenario
A user signs in to `https://app.other-domain.com` and works there for an hour. The app's backend verifies tokens via JWKS, so all looks fine. When the app calls `/oauth/userinfo` (profile refresh), or any other maintainerd route, it gets 401. Its refresh succeeds but the new token gets 401 as well. The app has no way to recover except a full re-login, and the error looks like "token invalid". Same-host apps never see this, which matches the owner's complaint that only same-host apps work. The default 24 h absolute session lifetime has the same effect a day later.

## Root cause
The RP's tokens reuse the OP browser session as their own liveness check, including its idle timer, while nothing an RP does keeps that timer fresh. The refresh grant and the request path apply different rules to the same `sid`.

## Recommended fix
Owner decision first (open question above). Two consistent options:
- **A (Auth0/Okta-like):** for tokens issued to a third-party client, check only that the session is not revoked and not past its absolute lifetime; skip the idle timer for them. Keep the idle timer for first-party tokens.
- **B (strict):** keep the idle check, and make the refresh grant check the bound session too, returning `invalid_grant` when it is gone, so the app re-authenticates cleanly instead of looping on 401 (this is the session half of OAU-026).

Either way, keep: `sid` on every interactive token, logout / "sign out everywhere" / password change revoking RP tokens through the session, the "token without `sid` is refused" rule, and the idle timeout for first-party surfaces. Make introspection apply the same rule (TOK-007).

## Acceptance criteria
- [ ] The request path, the refresh grant and introspection give the same answer for a token whose session is idle, expired or revoked.
- [ ] With option A, an external app's token keeps working at `/oauth/userinfo` after the identity session's idle window, and stops after logout.
- [ ] With option B, refresh after session idle-out returns `invalid_grant`.
- [ ] Logout still invalidates the external app's tokens at maintainerd.

## Tests to add
- Middleware test: third-party token, session idle past the window → expected answer per chosen option; revoked session → 401 in both options.
- Service test: refresh grant with a bound session that is revoked / idle / expired.
- Integration test: authorize as external client, advance clock 31 min, call `/oauth/userinfo`, refresh, call again.

## Related
OAU-026 (refresh ignores the bound session), TOK-007 (introspection), TOK-003 (another cause of self-rejection), AUN area 03 (session policy).

## Fix 2026-11-28 (uncommitted) — owner chose "refresh keeps the session alive"
- The OAuth refresh grant now calls `SessionValidator.ValidateAndTouch` on the family's `user_session_uuid` (wired to authn's session service in `internal/app/services.go`). A live session is touched, so an app that keeps refreshing keeps it alive; an ended session returns `invalid_grant` and mints nothing. Tokens with no session are not checked (unchanged).
- Same rule the first-party refresh already used (`internal/authn/service_refresh.go:258`).
- Tests: `TestExchangeRefreshToken_Session`.
- Still open: access tokens minted before the session ended are still rejected by maintainerd routes once it ends (intended); idle timeout still comes from the identity app's policy.

## Fix 2026-11-28 (sweep 4)
- Introspection now applies the request path's session rule: a JWT access token with `sid` is reported active only while that session is (`introspectedSessionIsLive`: resolves the user from `sub`/`client_id`, then `SessionValidator.ValidateAndTouch`, the same check the refresh grant uses). So the request path, the refresh grant and introspection agree after logout, revocation or idle-out (acceptance 1). Tokens without `sid` are not checked.
- With the owner's choice ("refresh keeps the session alive", earlier fix) the remaining items were intended behaviour.
- Test: `TestOAuthTokenService_IntrospectAsClient/a_token_whose_session_ended_is_inactive` (fails on the old code).
