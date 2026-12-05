# TOK-014: Unprefixed `access_token` / `refresh_token` cookies are read before the `__Host-` / `__Secure-` ones, defeating the cookie-prefix protection

| Field | Value |
|---|---|
| Status | ✅ Done |
| Type | Security |
| Severity | Medium |
| Confidence | Confirmed (traced in code). To confirm at runtime: from any sibling subdomain, set `access_token=<attacker's valid token>; Domain=<parent domain>; Path=/; Secure`. Then load the identity app as the victim. Expect API calls to run as the attacker. |
| Mode | Both |
| Component | `internal/platform/middleware/jwt_middleware.go:95-103`; `optional_auth_middleware.go:35-40`; `internal/authn/handler_login.go:371-387`; `internal/platform/cookie/cookie.go:88-117, 324-337` |
| Standard | RFC 6265bis §4.1.3 (`__Host-`/`__Secure-` prefixes); OWASP ASVS V3.4 (cookie-based session management), session fixation |

## Summary
The server only ever **sets** prefixed auth cookies (`__Host-access_token`, or `__Secure-` with `COOKIE_DOMAIN`). That prefix exists so a sibling subdomain cannot plant a session cookie. Every reader, however, checks the **unprefixed** legacy name first: `JWTAuthMiddleware`, `OptionalUserContextMiddleware`, `RequireFirstPartyClient`/`RequireManagementClient` (via `bearerOrCookieTokenWithScheme`), and the authn refresh/logout handlers. Any code that can set a cookie for the parent domain (another service's console, a tenant app, an XSS on any sibling host) can toss an `access_token` or `refresh_token` cookie. That cookie wins, and the victim silently operates inside the attacker's account (login CSRF / session swap).

## Evidence
1. Reader order (`jwt_middleware.go:95-102`):
   ```go
   if token == "" {
       for _, name := range []string{"access_token", "__Host-access_token", "__Secure-access_token"} {
           if cookie, err := r.Cookie(name); err == nil {
   ```
   The same order appears in `optional_auth_middleware.go:35`, `authn/handler_login.go:372` (access) and `:381` (`"refresh_token", "__Secure-refresh_token"`).
2. The writer never emits the unprefixed names. `cookie.go:113` (`accessTokenCookieName()` returns `authCookiePrefix() + "access_token"`) and `:117` (`"__Secure-refresh_token"`). They appear only in `ClearAuthCookies` as legacy (`:329-337`).
3. The stated intent (`cookie.go:137-139`): "The __Host- prefix prevents subdomain fixation attacks".

## Impact / failure scenario
The ecosystem hosts several apps under one parent domain (for example `console.maintainerd…`, `console.secret.maintainerd…`, tenant subdomains). An XSS in any of them can set `access_token` (or `refresh_token` scoped to `/api/v1/refresh-token`) for the parent domain. The victim then enrolls MFA, links a social identity, approves consent or enters PII into the attacker's account. Alternatively, a planted refresh cookie keeps re-issuing attacker sessions.

## Root cause
Backward-compatible cookie reading put the legacy unprefixed name first, so the weakest cookie has the highest precedence.

## Recommended fix
- Centralize reading in the cookie package (`cookie.AccessTokenFromRequest(r)`, `cookie.RefreshTokenFromRequest(r)`).
- Read only the name(s) this deployment issues: `__Host-` when `COOKIE_DOMAIN` is empty, otherwise `__Secure-`.
- If a migration window is needed, prefer prefixed names and ignore unprefixed ones whenever a prefixed cookie exists. Drop the legacy read after one refresh TTL (7 days).
- Replace the four call sites with the helper.

## Acceptance criteria
- [ ] A request carrying both `access_token` and `__Host-access_token` authenticates with the `__Host-` value.
- [ ] After the migration window, unprefixed cookies are ignored.
- [ ] Same for the refresh cookie.

## Tests to add
- Middleware and handler tests covering both cookies with different subjects: the prefixed cookie wins. With only an unprefixed cookie, the request is unauthenticated (post-window).

## Related
See 03-authn-mfa-sessions (refresh endpoint, logout).

## Fix 2026-11-28 (isolated fixer, `worktree-agent-a0cc963cf0d85887d`)
**Changed (branch `worktree-agent-a0cc963cf0d85887d`, commit `cce92509`).** `cookie.AccessTokenFromRequest` / `RefreshTokenFromRequest` read only the name this deployment issues (`__Host-access_token`, or `__Secure-access_token` with `COOKIE_DOMAIN`; `__Secure-refresh_token`). `JWTAuthMiddleware`, `bearerOrCookieTokenWithScheme` (optional auth, first-party and management guards) and the authn refresh/logout handlers use them. No migration window: the server has only ever set prefixed cookies, and `ClearAuthCookies` still clears every legacy name.
**Tests** (the middleware case fails without the fix): `TestAuthTokenFromRequest_ReadsOnlyTheIssuedName`, `TestJWTAuthMiddleware/unprefixed_cookie_alone_→_401`, `…/planted_unprefixed_cookie_does_not_shadow___Host-_→_200`. Existing tests now use the prefixed names.
