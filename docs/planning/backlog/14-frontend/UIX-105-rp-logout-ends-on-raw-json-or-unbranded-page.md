# UIX-105: RP-initiated logout ends on raw API JSON when there is no `post_logout_redirect_uri` or on error, and front-channel logout shows an unbranded server page

| Field | Value |
|---|---|
| Status | ✅ Done |
| Type | UX / Bug |
| Severity | Medium |
| Confidence | Confirmed (traced in code) |
| Mode | Both |
| Component | `web/identity/src/pages/oauth/end-session/OAuthEndSessionPage.tsx`, `web/identity/src/pages/logout/LogoutPage.tsx`, `internal/oauth/handler_session.go` |
| Standard | OIDC RP-Initiated Logout 1.0 §2-§4, Front-Channel Logout 1.0 §3 |
| Found | Frontend audit 2026-12-03 |

## Summary
`OAuthEndSessionPage` sends the top-level browser to the JSON API `/api/v1/oauth/end_session?…`. The backend then:
- redirects to `post_logout_redirect_uri` when given and valid ✅;
- answers `{"success":true,"message":"session ended"}` when there is none — the user sees raw JSON;
- answers an RFC 6749 JSON error for an invalid hint, a client mismatch or an unregistered URI — raw JSON again;
- with front-channel clients, renders an inline-styled `sans-serif` page that looks like neither app.

The SPA's branded `/logout` page ("You've been signed out / Sign in again") is never reached from this path.

## Evidence
- `OAuthEndSessionPage.tsx:19`: `window.location.assign(oauthEndSessionURL(window.location.search))`.
- `internal/oauth/handler_session.go:55-58` (error → `oerr.WriteJSON`), `:71-77` (no redirect → `resp.Success`), `:107-135` (front-channel template).

## Impact
A relying party that logs out without a redirect URI (allowed by the spec), or any mistake in its logout call, leaves the user on a JSON document under the tenant's login domain. Hosted UIs (Auth0, Keycloak) always end on a branded page.

## Recommended fix
1. Backend: when there is no valid redirect, 302 to the identity host's `/logout` (the seeded `post_logout_redirect_uri`); on error 302 to `/logout?error=<code>` instead of JSON, since this endpoint is now reached by top-level navigation.
2. Front-channel page: after the frames load, meta-refresh to the RP redirect or to `/logout`; give it the tenant's name and the same neutral layout as the SPA status page (no script needed; keep the strict CSP).
3. `LogoutPage` reads `error` and shows a status message via the shared status page (UIX-111); "Sign in again" keeps `client_id` (UIX-106).
4. Hint-less confirmation: name the client when `client_id` is present ("{App} asked to sign you out").

## Acceptance criteria
- [ ] Logout with no `post_logout_redirect_uri` ends on the branded `/logout` page.
- [ ] Logout with a bad hint or unregistered URI ends on a branded error message, not JSON.
- [ ] Front-channel logout ends on the RP redirect or `/logout`.

## Tests to add
- Backend handler tests for the three non-redirect outcomes.
- SPA: `OAuthEndSessionPage` (hint → immediate; no hint → confirm), `LogoutPage` error rendering.

## Related
OAU-002, OAU-007, `ffd81b79`, UIX-106, UIX-111.

## Fix 2026-12-03
Root cause: `/oauth/end_session` is reached by top-level navigation but answered JSON when there was no redirect URI or the request was refused, and the front-channel page was an unstyled server page.

Changes:
- Backend `internal/oauth/handler_session.go`: no `post_logout_redirect_uri` → 302 to the hosted login's `/logout` on the request's own identity host (`RequestTenantFromContext` → `shared.FrontendURL`), `client_id` kept. A refused request (bad hint, client mismatch, unregistered URI) → 302 to `/logout?error=<code>`; the session is not ended and nothing is sent to the unvalidated URI. The front-channel page always moves on (meta refresh to the RP or `/logout`), with a neutral system-font layout and dark mode inside the existing strict CSP (no script).
- SPA `LogoutPage` reads `error` and says "Sign-out could not be completed … you are still signed in here" with the user copy for the code (never the bare code); "Sign in again" keeps the client (UIX-106).
- OpenAPI describes the new landing behaviour.

Left open: naming the client on the hint-less "Sign out?" confirmation needs a public client-name lookup.

Tests: Go `TestOAuthSessionHandler_EndSession_GET` (no redirect → `/logout?client_id=app`; refused → `/logout?error=invalid_request`, no cookie cleared, evil URI not followed), POST variant, `TestOAuthPublicRoute_EndSessionNeedsNoAccessToken` (302); SPA `pages/logout/LogoutPage.test.tsx`.
