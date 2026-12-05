# UIX-001: "Log out" in the console leaves the admin signed in: the logout POST fails CSRF, and the SSO session is never ended

| Field | Value |
|---|---|
| Status | ✅ Done |
| Type | Security · Bug |
| Severity | High |
| Confidence | Confirmed (traced in code, not run in a browser) |
| Mode | Console |
| Component | `web/console/src/services/api/auth/index.ts`, `components/navigation/AppTopNav.tsx`, `services/api/oauth/index.ts`, `services/api/oauth-session.ts`, `services/api/client.ts` |
| Standard | OWASP ASVS V3.3.1 (logout invalidates the session), OIDC RP-Initiated Logout 1.0, OWASP CSRF double-submit |
| Found | Frontend audit 2026-12-03 |

## Summary
Since `9dfd2702` (AUN-012) the public `/logout` runs the CSRF double-submit check whenever the request carries an auth cookie. The console's logout posts there with its cookies and no `X-CSRF-Token`, so the backend answers 403. The console ignores the error, navigates to `/login`, bootstrap finds the session still valid, and the guard sends the admin back to `/dashboard`.

Even when the POST worked, the console never ended the hosted-identity SSO session: the menu calls `logout()`, not `logoutViaIdentity()`. Clicking "Sign in" re-enters silently. And the `id_token_hint` it would send is always empty, because cookie-mode token responses no longer carry the ID token in the body (`04ec34c1`, `7d0a4759`).

## Evidence
Menu (`components/navigation/AppTopNav.tsx:149`):
```tsx
<DropdownMenuItem className="cursor-pointer" onClick={() => logout()}>
```
Logout (`services/api/auth/index.ts:103-110`): no CSRF header, error swallowed.
```ts
await axios.post(`${API_CONFIG.PUBLIC_BASE_URL}${API_ENDPOINTS.AUTH.LOGOUT}`, {}, { withCredentials: true })
} catch { /* best-effort — still clear client state and land on /login */ }
```
Backend gate (`internal/authn/routes.go:13-24,126`; `internal/platform/middleware/csrf.go:12-15,62-90`): cookie present → `__Host-csrf` cookie and `X-CSRF-Token` header must match, else 403. `grep -ri csrf web/console/src` finds nothing outside tests.

Authenticated user on `/login` is sent home (`utils/postAuthRoute.ts:119-121`).

The hint is read from a field the server strips (`services/api/oauth/index.ts:158`; `internal/oauth/cookie_delivery.go:79`). `logoutViaIdentity` (`services/api/auth/index.ts:55-79`) is unused and builds the end-session URL from the env fallback `API_CONFIG.IDENTITY_BASE_URL`, not the tenant's `identityUrl`.

## Impact
An admin on a shared or kiosk machine clicks "Log out", sees the login page flash, and is back in the console. Anyone who uses the browser next has full, step-up-capable management access until the access cookie expires. The SSO session also survives, so every other app on the tenant stays signed in.

## Recommended fix
1. In the shared axios client, read `__Host-csrf` and send it as `X-CSRF-Token` on every unsafe method (identity already does this, `web/identity/src/services/api/client.ts:60-67`). If no CSRF cookie exists yet, make one safe GET on the public plane first (any route behind `CSRFMiddleware` issues it), or have the backend issue it with the token exchange.
2. Make "Log out" one function: POST public `/logout` (with the CSRF header) **and** then RP-initiated logout at the tenant's `identityUrl` (`/oauth/end_session`) with `client_id` and `post_logout_redirect_uri=<origin>/logout`. Accept that, with no hint, identity shows its confirmation page (`443dcf94`); or ask the backend to return the `sid`/hint in a non-credential form.
3. If the POST fails, do not pretend: show "Sign-out did not complete" and still run the end-session redirect, which clears the server session on the identity side.
4. Delete `logoutAndRedirect` with the switcher (UIX-099) and the dead `setSessionIdTokenHint` path if no hint can be obtained.

Preserves: httpOnly cookie delivery, no refresh credential in the console, `/logout` landing on `/login` without SSO bounce, the cross-app sign-out behaviour.

## Acceptance criteria
- [ ] After "Log out", reloading any console URL starts a fresh interactive sign-in; `GET /account` returns 401.
- [ ] After "Log out", the identity app on the same tenant is signed out too.
- [ ] Every unsafe request the console sends on a cookie session carries `X-CSRF-Token` equal to `__Host-csrf`.
- [ ] A failed logout POST is visible to the user, not swallowed.

## Tests to add
- `services/api/client.csrf.test.ts`: unsafe methods get the header from the cookie; safe methods do not.
- `services/api/auth/logout.test.ts`: logout posts with the header, then navigates to `<identityUrl>/oauth/end_session?client_id=…&post_logout_redirect_uri=…`; a 403 shows the error and still redirects.
- e2e (UIX-019): sign in → log out → reload → login required.

## Related
AUN-012, OAU-007, ECO-007, TST-022 (CSRF wiring untested), UIX-099, UIX-019.

## Fix 2026-12-03
- `services/api/client.ts`: a request interceptor echoes `__Host-csrf` as `X-CSRF-Token` on every unsafe method (both planes are same-origin, so one cookie covers all). `ensureCsrfToken()` makes one public GET behind `CSRFMiddleware` when the cookie is missing, so the console (which never hits a CSRF-protected GET otherwise) has one before `/logout`.
- `services/api/auth/index.ts`: one `logout(identityUrl)`: ensure the cookie, POST public `/logout` with the header, clear the marker, then `window.location.replace(<tenant identityUrl>/oauth/end_session?client_id=…&post_logout_redirect_uri=<origin>/logout)`. `logoutViaIdentity` and the dead `id_token_hint` path (`setSessionIdTokenHint`, never populated in cookie mode) are removed. The top-nav menu passes the tenant's `identityUrl`.
- A failed POST is recorded in `sessionStorage`; the new `/logout` landing (`pages/logout/LogoutPage.tsx`) then says "Sign-out did not complete" with "Try again"; a clean logout goes straight to `/login` (no SSO bounce, unchanged).
- Preserved: httpOnly cookies, no refresh credential, `/login` never auto-redirects, the reload-loop guard.
- No backend change: `/logout` keeps its CSRF gate.
- Tests: `services/api/client.csrf.test.ts` (header on POST/PUT/DELETE, not on GET, none without a cookie, `ensureCsrfToken` probes only when missing), `services/api/auth/logout.test.ts` (POST then end_session URL; a 403 is recorded and still redirects). Both fail on the old code (no interceptor; old logout never navigated to end_session).
- Open: the e2e "sign in → log out → reload" needs a browser harness (UIX-019).
