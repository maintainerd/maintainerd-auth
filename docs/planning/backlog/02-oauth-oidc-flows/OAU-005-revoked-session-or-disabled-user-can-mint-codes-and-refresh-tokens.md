# OAU-005: A token from a revoked session or a disabled user can still mint authorization codes and fresh refresh tokens

| Field | Value |
|---|---|
| Status | ✅ Done |
| Type | Security |
| Severity | High |
| Confidence | Confirmed (traced in code) |
| Mode | Both |
| Component | `internal/platform/middleware/optional_auth_middleware.go`, `internal/oauth/service_token.go` (`exchangeAuthorizationCode`, `exchangeRefreshToken`, `generateTokens`), `internal/oauth/service_device.go`, `internal/oauth/service_ciba.go` |
| Standard | RFC 9700 §4.14 (refresh token revocation), OWASP ASVS 3.3.1/3.3.3 (logout & session termination), OIDC Core §3.1.2.3 |

## Summary
`/oauth/authorize` resolves the caller's session through `OptionalUserContextMiddleware`, which deliberately skips session-revocation and user-status checks. The token endpoint then mints tokens (including a brand-new refresh-token family when `offline_access` is requested) without checking the user's status or whether the bound session is still live, and the refresh grant never checks either. So after an admin disables a user, or after logout / "sign out everywhere" revokes sessions and refresh tokens, any still-unexpired access token (≤ 15 min, any client) can be turned into a new code → new refresh token → indefinite access.

## Evidence
`internal/platform/middleware/optional_auth_middleware.go:46-51` (comment) and `:56-111` (body) — no `ValidateSessionFromRequest`, no `userStatusGrantsAccess`:
```go
// Session revocation is not re-checked here: an expired token fails JWT
// validation and logout clears the auth cookies, so a missing or stale cookie
// naturally resolves to the unauthenticated branch.
```
Contrast `internal/platform/middleware/user_middleware.go:69-73,92-98,116-118` where the hard path checks both. The comment's assumption fails for Bearer-presented tokens (OAU-001) and for any client that kept the token.

`internal/oauth/service_token.go:289` (code grant) and `:484` (refresh grant) load the user with `FindByID` and never check `user.Status`; `exchangeRefreshToken` (`:356-570`) never consults `user_sessions` for `storedToken.UserSessionUUID`. `internal/user/repository_user.go:207-210` states the status gate must live in "the login/refresh services for token issuance" — the OAuth token service is not one of them.

`internal/user/service_user.go:761-783` (`revokeLiveCredentials`) revokes sessions and *existing* OAuth refresh tokens at disable time, but nothing prevents new ones from being minted afterwards. Device (`service_device.go:353`) and CIBA (`service_ciba.go:353`) issuance also skip the status check.

## Impact / failure scenario
1. Attacker steals U's access token (or a malicious RP holds one). Admin detects compromise and sets U to `suspended` at T0 (sessions + refresh tokens revoked).
2. At T0+5 min, attacker calls `GET /api/v1/oauth/authorize?client_id=<public client>&scope=openid offline_access&code_challenge=…` with `Authorization: Bearer <stolen token>` → code (bound to the revoked `sid`).
3. `POST /oauth/token` → new access token + new refresh token family; refresh grant keeps working past the 7-day TTL by rotation. Account disable / password reset / "sign out everywhere" are bypassed.

## Root cause
The OAuth token service treats "a code/refresh token row exists" as sufficient authority and relies on upstream revocation having caught every credential, while the authorize endpoint accepts sessions without the liveness checks the rest of the API applies.

## Recommended fix
- `OptionalUserContextMiddleware`: apply the same session validation and user-status gate as `UserContextMiddleware`; on failure treat the request as unauthenticated (`login_required`) instead of rejecting.
- Token issuance (`exchangeAuthorizationCode`, `exchangeRefreshToken`, device, CIBA, token exchange): refuse with `invalid_grant` when the user is not active; for codes, refuse when the bound `user_session_uuid` is revoked.
- Refresh grant: decide and document the offline semantics — either (a) session-bound refresh tokens die with their session (check `user_sessions.revoked_at` / expiry), or (b) offline tokens survive session end but are revoked by explicit logout-everywhere/disable (already true) and never minted from a revoked session.

## Acceptance criteria
- [ ] With a revoked session or non-active user, `/oauth/authorize` returns `login_required`.
- [ ] Code / refresh / device / CIBA grants for a non-active user return `invalid_grant`.
- [ ] A code whose session was revoked between issuance and redemption cannot be redeemed.

## Tests to add
- Middleware test: valid JWT whose `sid` is revoked → no auth context set.
- Token service tests: suspended user on code grant and refresh grant → `invalid_grant`.
- Regression: active user flows unchanged.

## Related
OAU-001 (Bearer tokens accepted as hosted-login session), OAU-026 (refresh lifetime / session expiry). Area 03 (session lifecycle), area 06 (user status).

## Fix 2026-11-28
- `OptionalUserContextMiddleware` (authorize's session) now applies the account-status gate and the session check of the hard path; failing either means no session (`login_required`). `validateSessionWith` was split into `checkSession` (decision) + response writing so both paths share it.
- Code, refresh, device and CIBA grants refuse an inactive or deleted user with `invalid_grant` (`userMayGetTokens`). A code whose browser session ended between issuance and redemption is `invalid_grant` (session validator, as the refresh grant already did).
- The OAuth user adapter (`internal/app/adapters_oauth.go`) now maps `Status`.
- Deleted user (nil) is now `invalid_grant` instead of `server_error`; four existing tests updated.
- Tests: `TestTokenGrants_RefuseInactiveUserOrEndedSession/*` (oauth), `TestOptionalUserContextMiddleware_DeadSessionOrInactiveUser` (middleware). All failed before the fix.
