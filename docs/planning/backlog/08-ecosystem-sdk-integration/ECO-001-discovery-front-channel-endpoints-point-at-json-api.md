# ECO-001: Discovery advertises JSON/bearer-only API routes as the browser front-channel endpoints, so no standard OIDC library can log a user in or out

> 🔁 **Duplicate of [OAU-002](../02-oauth-oidc-flows/OAU-002-discovery-browser-endpoints-point-at-json-api.md)** (lead review 2026-10-15). Fix and track on OAU-002; this ticket is kept for its additional evidence.

| Field | Value |
|---|---|
| Status | 🔁 Duplicate of [OAU-002](../02-oauth-oidc-flows/OAU-002-discovery-browser-endpoints-point-at-json-api.md) |
| Type | Bug · Spec compliance |
| Severity | Critical |
| Confidence | Confirmed (traced in code; the team's own comments in core confirm the runtime behaviour) |
| Mode | Both |
| Component | maintainerd-auth `internal/oauth/handler_discovery.go`, `handler_authorize.go`, `routes.go`; maintainerd-sdk-javascript `src/oauth.ts` |
| Standard | OIDC Discovery 1.0 §3 (`authorization_endpoint`, `end_session_endpoint`); RFC 6749 §3.1 / §4.1.1; OIDC RP-Initiated Logout 1.0 §2 |

## Summary
`/.well-known/openid-configuration` tells every relying party that the authorization endpoint is `{APP_PUBLIC_HOSTNAME}/api/v1/oauth/authorize` and the logout endpoint is `{APP_PUBLIC_HOSTNAME}/api/v1/oauth/end_session`. Neither works when a browser navigates to it: `/authorize` only ever returns JSON (`login_required`, `{redirect_uri}`), and `/end_session` sits behind `JWTAuthMiddleware`, so a top-level navigation with `id_token_hint` gets a 401. The pages that do work live on a different host (the hosted identity app's `/authorize` and `/oauth/end-session`), and discovery never mentions them. Every standard library (oidc-client-ts, AppAuth, next-auth, Spring Security, ASP.NET, passport, go-oidc + x/oauth2) and the project's own JS SDK follow discovery, so interactive login breaks on the first step.

## Evidence
`maintainerd-auth/internal/oauth/handler_discovery.go:29-46`:
```go
issuer := config.AppPublicHostname
doc := OAuthDiscoveryResponseDTO{
    Issuer:                issuer,
    AuthorizationEndpoint: issuer + "/api/v1/oauth/authorize",
    ...
    EndSessionEndpoint:          issuer + "/api/v1/oauth/end_session",
```
`maintainerd-auth/internal/oauth/handler_authorize.go:137` (no session) and `:154` (with session). The handler writes JSON and never redirects:
```go
apperror.NewOAuthLoginRequired("authentication required").WriteJSON(w)
...
resp.Success(w, OAuthAuthorizeResponseDTO{ RedirectURI: result.RedirectURI }, "Authorization successful")
```
`maintainerd-auth/docs/features/oauth2-oidc.md:15` documents this: "It is **API-only**: the authorization endpoint never renders HTML".

`maintainerd-auth/internal/oauth/routes.go:83,104-105`: `/end_session` is registered inside the group that runs `middleware.JWTAuthMiddleware`. `jwt_middleware.go:78-107` accepts only a `Bearer`/`DPoP` header or an `access_token`/`__Host-access_token` cookie. A browser navigating from a relying party's domain to the API host sends neither, because the hosted login's cookies are host-only on the identity app host.

The browser-capable pages are on another host: `maintainerd-auth/web/identity/src/App.tsx:78-79` (`/authorize`, `/oauth/authorize`) and `:92-93` (`/oauth/end_session`, `/oauth/end-session`).

Core already works around this by hand. `maintainerd/internal/server/capabilities.go:129-133`:
```
// Auth's discovery document advertises authorization_endpoint as
// issuer + "/api/v1/oauth/authorize", but that route answers JSON (an
// OAuth login_required error, or {redirect_uri}) — it never redirects a
// browser.
```
`maintainerd/web/console/src/auth/identity.test.ts:58-61` says the same thing.

The JS SDK still follows discovery. `maintainerd-sdk-javascript/src/oauth.ts:113` uses `window.location.assign(\`${p.authorization_endpoint}?...\`)` and `:240-244` sends logout to `p.end_session_endpoint`.

Causal chain: RP fetches discovery → redirects the browser to `authorization_endpoint` → the browser renders a JSON `login_required` body → login is dead. Logout: the RP redirects to `end_session_endpoint` → 401 JSON → the IdP session stays alive.

## Impact / failure scenario
- (a) SPA, (b) server-side web app, and (e) mobile app integrations fail on the first redirect with every discovery-driven library. The developer sees a raw JSON error (`login_required` / `invalid_request`) on the API domain. This matches the owner's report of "invalid request" whenever the app is on another domain.
- RP-initiated logout never ends the IdP session, so the next login is silent SSO (a shared-computer risk).
- Each first-party app has hand-written host juggling: core (`capabilities.go`), the core console, and the secret console (see ECO-007). Each copy is a place to get it wrong.

## Root cause
The two-host design (an identity app that hosts the UI, and an API host that is the issuer) was never carried into discovery. Discovery is built mechanically from `APP_PUBLIC_HOSTNAME` (the API host). The front-channel endpoints are the only ones a browser navigates to, and the only ones that must point at the identity app.

## Recommended fix
Pick one. Option 1 is preferred because it keeps a single issuer URL and needs no client changes.
1. Make `GET {issuer}/api/v1/oauth/authorize` and `GET {issuer}/api/v1/oauth/end_session` browser-capable. On a navigation (`Sec-Fetch-Mode: navigate`, or `Accept: text/html`, or any request without `X-Requested-With`/JSON accept), respond `302` to `{tenant identity host}/authorize?{original query}` or `/oauth/end-session?...`. Keep the JSON contract for the hosted SPA's XHR calls, either behind a distinct internal path or selected by `Accept: application/json`.
2. Or advertise the hosted pages in discovery: `authorization_endpoint = APP_FRONTEND_IDENTITY_HOSTNAME + "/authorize"` and `end_session_endpoint = ... + "/oauth/end-session"`. This must also handle the per-tenant host (ECO-002).
- Move `/end_session` out of `JWTAuthMiddleware`. Per RP-Initiated Logout §2 it must work with only `id_token_hint` + `client_id`. Validate the hint signature and ignore expiry, as the spec allows.
- Delete the workarounds afterwards (`capabilities.go` `AuthAuthorizeEndpoint`, the console `identityBaseUrl` plumbing).

## Acceptance criteria
- [ ] `oidc-client-ts` `signinRedirect()` configured only with `authority = APP_PUBLIC_HOSTNAME` reaches the hosted login page and completes code+PKCE for a client on `https://app.other-domain.test`.
- [ ] `golang.org/x/oauth2` + `coreos/go-oidc` `NewProvider(issuer)` → `AuthCodeURL` → login completes.
- [ ] Navigating to discovery's `end_session_endpoint` with `id_token_hint` + `post_logout_redirect_uri` ends the IdP session and redirects, with no bearer header and no cookie on the API host.
- [ ] The JS SDK `OAuthClient.login()`/`logout()` work unchanged against the fixed discovery.

## Tests to add
- Handler test: `GET /oauth/authorize` with `Sec-Fetch-Mode: navigate` returns 302 to the identity host (system and tenant host), preserving the query.
- Handler test: `GET /oauth/end_session?id_token_hint=…` without `Authorization` succeeds.
- An e2e conformance run of the OpenID Foundation "Basic RP" plan, or at minimum an oidc-client-ts headless test against a compose stack.

## Related
ECO-002 (the per-tenant host is not discoverable), ECO-007 (console logout URLs), ECO-021 (silent auth), ECO-025 (JS SDK issuer config). Area 02 (OAuth flows) should own the server-side fix.

## Fix 2026-11-28
Fixed under [OAU-002](../02-oauth-oidc-flows/OAU-002-discovery-browser-endpoints-point-at-json-api.md#fix-2026-11-28). Discovery now advertises the hosted login SPA (`{APP_FRONTEND_IDENTITY_HOSTNAME}/oauth/authorize`, `/oauth/end_session`) as `authorization_endpoint` / `end_session_endpoint`. The per-tenant login host is still open (ECO-002).
