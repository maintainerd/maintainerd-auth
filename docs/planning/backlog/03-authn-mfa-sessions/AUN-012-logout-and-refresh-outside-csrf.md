# AUN-012: `/logout` and `/refresh-token` are cookie-authenticated state-changing endpoints mounted outside CSRFMiddleware

| Field | Value |
|---|---|
| Status | ✅ Done |
| Type | Security |
| Severity | Medium |
| Confidence | Confirmed (traced in code) |
| Mode | Both |
| Component | `internal/server/router.go`, `internal/authn/routes.go`, `internal/platform/middleware/csrf.go` |
| Standard | OWASP ASVS v4 V4.2.2 (CSRF on state-changing operations); OWASP CSRF Prevention Cheat Sheet ("logout CSRF") |

## Summary
`CSRFMiddleware` is applied to one group on the public router — the cookie-auth self-service routes. `POST /api/v1/logout` and `POST /api/v1/refresh-token` are mounted in `LoginPublicRoute`, outside that group, yet both act purely on ambient cookies: logout revokes the user's session and can revoke the trusted device, and refresh rotates (and invalidates) the refresh credential. A cross-site page can therefore force either action on a signed-in visitor.

## Evidence

Both endpoints are registered inside the login group — `internal/authn/routes.go:98`
```go
		r.Post("/refresh-token", loginHandler.RefreshToken)
		// Logout endpoint (clears cookies if they exist)
		r.Post("/logout", loginHandler.Logout)
```
and `LoginPublicRoute` is mounted in the credential group (`internal/server/router.go:252`), not the CSRF group, which starts at `router.go:274`:
```go
		api.Group(func(cookieAuth chi.Router) {
			cookieAuth.Use(securityMiddleware.CSRFMiddleware)
			cookieAuth.Use(securityMiddleware.RequireFirstPartyClient(application.ClientService))
			user.ProfileRoute(...); user.AccountRoute(...); mfa.MFAPublicRoute(...)
```

Both handlers read their credential from cookies with no header requirement — `internal/authn/handler_login.go:352`
```go
	accessToken := extractAccessToken(r)
	if accessToken != "" { _ = h.loginService.Logout(r.Context(), accessToken) }
	cookie.ClearAuthCookies(w)
	if strings.EqualFold(r.URL.Query().Get("forget_device"), "true") {
		h.loginService.ForgetTrustedDevice(r.Context(), cookie.TrustedDeviceValue(r))
```
and `handler_login.go:407`
```go
		refreshToken = extractRefreshToken(r)
```

`CSRFMiddleware` exempts `Authorization`-bearing requests by design (`csrf.go:57`), so adding it would not break bearer clients.

The practical exposure depends on the deployment's `COOKIE_SAMESITE` (default `"lax"`, `internal/platform/config/config.go:300`): a `lax` cookie is not sent on a cross-site `POST`, so a plain form/fetch CSRF fails. It becomes live when an operator sets `COOKIE_SAMESITE=none` (required for a cross-site SPA/API split — which this product explicitly supports, see the cross-origin note in `middleware.ResolveRequestTenant`), and in any browser that does not enforce SameSite defaults. The middleware's own comment says it exists exactly for that case (`csrf.go:34-36`).

## Impact / failure scenario
- **Forced logout** — any site can sign the visitor out of the hosted identity/console surface; with `?forget_device=true` it also revokes their trusted-device row, forcing MFA on the next login. Annoyance-grade alone, but it is also a useful primitive: forcing a re-login at a moment of the attacker's choosing is a standard setup step for phishing and for session-fixation chains.
- **Forced refresh** — because rotation revokes the presented refresh credential, a cross-site burst of `/refresh-token` calls can push a victim's token family through the reuse-detection path (`service_refresh.go:307`) and get the whole family revoked, i.e. a targeted denial of service on a signed-in user that looks like a token-theft alarm in the logs.

## Root cause
CSRF was scoped to the "self-service" route group rather than to "every cookie-authenticated state-changing route", and these two live in the login group for unrelated reasons (they share the login handler).

## Recommended fix
- Apply `CSRFMiddleware` to `/logout` and `/refresh-token` as well. The exemption for `Authorization`-header callers already in the middleware keeps bearer/CLI clients working, and the identity SPA already sends `X-CSRF-Token` on every unsafe request (`web/identity/src/services/api/client.ts:79`).
- Preferably restructure so the rule is "any route that reads an auth cookie carries CSRF", enforced by a shared middleware stack rather than per-group `Use` calls.
- Make `COOKIE_SAMESITE=none` deployments explicit in `docs/contributing/environment-variables.md` as the configuration where this protection becomes load-bearing.

## Acceptance criteria
- [ ] A cookie-authenticated `POST /logout` without a matching `X-CSRF-Token` is rejected with 403.
- [ ] The same for `POST /refresh-token`.
- [ ] A request carrying `Authorization: Bearer ...` is unaffected.
- [ ] Both SPAs still log out and refresh successfully.

## Tests to add
- `internal/platform/middleware/csrf_test.go`: already covers the middleware; add route-level coverage asserting both paths are wrapped.
- `internal/authn/routes_test.go`: cookie-auth POST to `/logout` and `/refresh-token` without the header → 403; with the header → 200.

## Related
- Area 05 (platform infra) owns `CSRFMiddleware` and the `SameSite` configuration.
- Area 02 (OAuth) — refresh-token family revocation semantics live in `service_refresh.go`.

## Fix 2026-11-28
Commit ce60b838. `LoginPublicRoute` mounts `/refresh-token` and `/logout` behind `csrfWhenCookieAuthenticated` (`internal/authn/routes.go`). It runs the existing `CSRFMiddleware` when the request carries an access, refresh or trusted-device cookie, so a cross-site form cannot drive them. A client that sends its refresh token in the body and has no cookies is unaffected, and so is a bearer caller (the middleware already exempts Authorization-header requests). The identity SPA's axios client already sends `X-CSRF-Token` on every unsafe request, including its single-flight refresh.
- Test: `TestLoginPublicRoute_CookieRefreshAndLogoutRequireCSRF`. It fails without the fix.
- Not done: the `COOKIE_SAMESITE=none` docs note.
