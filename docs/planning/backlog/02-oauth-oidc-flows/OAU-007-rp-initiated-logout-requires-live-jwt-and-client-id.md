# OAU-007: RP-Initiated Logout dead-ends unless the user still holds a live access-token cookie, ignores expired id_token_hint, and needs client_id to redirect

| Field | Value |
|---|---|
| Status | ✅ Done |
| Type | Spec compliance |
| Severity | High |
| Confidence | Confirmed (traced in code) |
| Mode | Both |
| Component | `internal/oauth/routes.go`, `internal/oauth/handler_session.go`, `internal/oauth/service_session.go`, `web/identity/src/pages/oauth/end-session/OAuthEndSessionPage.tsx` (in-flight file) |
| Standard | OIDC RP-Initiated Logout 1.0 §2–§3 (id_token_hint MAY be expired; client_id OPTIONAL; OP SHOULD confirm logout), OWASP ASVS 3.3.1 |

## Summary
`/oauth/end_session` is mounted behind `JWTAuthMiddleware`, so a logout navigation only reaches the handler if the browser still has a valid access-token cookie (15-minute TTL) on the host it navigates to. When it does reach the handler, an `id_token_hint` older than the ID-token TTL (1 h) is rejected as invalid, so the server-side session is not terminated; and `post_logout_redirect_uri` is only honoured when `client_id` is also sent, although the spec makes `client_id` optional and expects the OP to derive the client from the hint. In practice RP logout often shows a 401 JSON page and leaves the IdP session alive, so the next login silently SSOs the user back in.

## Evidence
`internal/oauth/routes.go:82-105` — end_session inside the authenticated group:
```go
r.Use(middleware.JWTAuthMiddleware)
...
r.Get("/end_session", sessionHandler.EndSession)
r.Post("/end_session", sessionHandler.EndSession)
```
`internal/platform/middleware/jwt_middleware.go:104-107` → `401 "No valid authentication found"` when no bearer/cookie. `internal/platform/jwt/jwt.go:27-28` — access token 15 min, ID token 1 h. `web/identity/src/pages/oauth/end-session/OAuthEndSessionPage.tsx:10` does a top-level `window.location.assign(<api>/oauth/end_session?…)` without refreshing the session first.

`internal/oauth/service_session.go:168-196` — the hint goes through full validation including `exp`; on failure the user is silently not identified:
```go
claims, err := oauthSessionValidateTokenWithContext(ctx, req.IDTokenHint)
if err == nil {
    if sub, ok := claims["sub"].(string); ok && sub != "" {
        user, _ := s.userRepo.FindBySubAndClientID(sub, req.ClientID)
```
With no `client_id` in the request, `FindBySubAndClientID(sub, "")` joins `clients.identifier = ''` (`internal/app/adapters_oauth.go:147-170`) and finds nobody. `:292-296` — `validateClientPostLogoutRedirect` returns false when `clientID == ""`, so no redirect is issued even for a registered logout URI. The handler also ignores who the authenticated caller is (any bearer can submit any user's ID token).

## Impact / failure scenario
- Spring Security `OidcClientInitiatedLogoutSuccessHandler` (sends `id_token_hint` + `post_logout_redirect_uri`, no `client_id`) → user is not identified, no redirect → JSON `{"success":true,"message":"session ended"}` page; IdP session survives.
- Any RP whose user clicks "log out" > 15 min after their last IdP interaction → 401 JSON, nothing terminated, cookies not cleared.
- After 1 h, even with a valid cookie, the hint is "invalid" → only cookies cleared, `user_sessions` row and refresh tokens stay live.

## Root cause
End-session was implemented as an authenticated API call rather than a browser endpoint keyed on `id_token_hint`, and the hint is validated as if it were a bearer credential.

## Recommended fix
- Mount `GET/POST /oauth/end_session` outside the JWT group; if a hosted-login session cookie is present, use it to identify the session; otherwise use the hint.
- Validate `id_token_hint` signature + `iss` + `aud` (must be a client of this tenant) but **ignore `exp`** (and accept keys within the retention window); derive the client from `aud`/`azp` when `client_id` is absent; if both are present they must match.
- Validate `post_logout_redirect_uri` against that client's `logout_uri` entries; append `state`.
- If neither a hint nor a session is present, show a confirmation page (logout CSRF protection) instead of acting.
- Serve it as a browser endpoint per OAU-002 (302 to the tenant SPA or straight to the RP).

## Acceptance criteria
- [ ] Logout with an expired (but authentic) `id_token_hint` and no `client_id` terminates the referenced session (`sid`) and redirects to the registered `post_logout_redirect_uri` with `state`.
- [ ] Logout works with no access-token cookie present.
- [ ] Unregistered `post_logout_redirect_uri` → no redirect (logged-out confirmation page).
- [ ] `id_token_hint` from another tenant's client is ignored.

## Tests to add
- Service tests: expired hint; hint without client_id; client_id/aud mismatch; unregistered redirect.
- Route test: end_session reachable without Authorization header.

## Related
OAU-002 (end_session_endpoint host), OAU-003 (hint signed by rotated key fails), OAU-021 (back-channel logout not delivered). Area 03 (session termination).

## Re-audit 2026-11-28
Two extra points, same root cause:
- The hint is validated with `ValidateTokenWithContext` (`internal/oauth/service_session.go:169`), which does not check `token_type`, so an access token is accepted as `id_token_hint`. The fix's hint validation should also require `token_type = id_token`.
- The JWT gate adds nothing: `EndSession` (`service_session.go:161-226`) never reads the authenticated user, so the 401 is pure loss (and the caller is never compared with the hint's `sub`).
Also: the console field for `frontchannel_logout_uri` exists (`internal/client/types.go:88`) but nothing renders front-channel iframes — see OAU-021.

## Fix 2026-11-28
- `GET/POST /oauth/end_session` moved out of the `JWTAuthMiddleware` + `UserContextMiddleware` group into its own unauthenticated group (still behind `RequestTenantMiddleware` and the optional rate limiter) in `internal/oauth/routes.go`. `EndSession` never read the caller, so the gate only produced the 401 JSON when the access cookie had expired. Cookies are still cleared and the registered `post_logout_redirect_uri` still honoured.
- `id_token_hint` must now carry `token_type = id_token` (`service_session.go`); an access token (any client's or API's) no longer identifies the user to log out.
- Existing EndSession service tests now use real ID tokens as hints.
- Tests: `TestOAuthSessionService_EndSession_HintMustBeIDToken`, `TestOAuthPublicRoute_EndSessionNeedsNoAccessToken` (GET and POST without Authorization → 200). Both fail against the old code (overlay).
- Left open: expired-but-authentic hints are still rejected (needs a signature-only validator in `internal/platform/jwt`); client is not derived from the hint's `aud` when `client_id` is absent; no logout confirmation page; caller/`aud` tenant check.

## Fix 2026-11-28 (sweep)
- `EndSession` (`internal/oauth/service_session.go`): with a valid ID-token hint and no `client_id`, the client is the hint's `aud` (string or one-element array, `idTokenAudience`), so the user lookup and the `post_logout_redirect_uri` check work without `client_id`. A `client_id` different from the hint's `aud` is now refused with `invalid_request` (RP-Initiated Logout 1.0 §2 "MUST verify"; Keycloak answers the same), instead of being ignored.
- Tests: `TestOAuthSessionService_EndSession_ClientFromHintAudience` (fails on the old code via `-overlay`); `TestOAuthSessionService_EndSession/id_token_hint_for_another_client_is_refused` replaces the old "no client match, no revoke" case.
- Left open: an expired-but-authentic hint is still ignored (needs a signature-only validator in `internal/platform/jwt`, another fixer's area); no logout confirmation page when there is no hint.

## Fix 2026-11-28 (sweep 4)
- New `jwt.ValidateIDTokenHint`: the same signature/key/issuer/required-claim/denylist checks as `ValidateTokenWithContext`, without the time checks (`WithoutClaimsValidation`). `EndSession` uses it for `id_token_hint`, so an expired but authentic ID token still names the session and client to log out (RP-Initiated Logout 1.0 §2). `token_type = id_token` is still required. Back-channel logout tokens keep the strict validator.
- Logout confirmation (as Keycloak): `OAuthEndSessionPage` signs out at once when an `id_token_hint` is present; without one it asks "Sign out?" (Sign out / Stay signed in) before calling `end_session`, so a cross-site GET cannot log the user out silently.
- Tests: `TestValidateIDTokenHint_AcceptsExpiredButAuthentic` (expired accepted; forged signature and foreign issuer refused). Fails on the old code (function did not exist).
- Unverified (npm not run): `web/identity/src/pages/oauth/end-session/OAuthEndSessionPage.tsx`. Note: the console's logout sends a hint only when it still has the ID token in memory; without it the console user now sees the confirmation.
