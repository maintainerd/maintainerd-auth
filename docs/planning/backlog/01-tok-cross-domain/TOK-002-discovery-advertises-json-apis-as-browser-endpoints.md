# TOK-002: Discovery advertises JSON XHR APIs as the browser-facing authorization_endpoint and end_session_endpoint, so standard RP redirects (including maintainerd's own JS SDK) land on a JSON blob

> 🔁 **Duplicate of [OAU-002](../02-oauth-oidc-flows/OAU-002-discovery-browser-endpoints-point-at-json-api.md)** (lead review 2026-10-15). Fix and track on OAU-002; this ticket is kept for its additional evidence.

| Field | Value |
|---|---|
| Status | 🔁 Duplicate of [OAU-002](../02-oauth-oidc-flows/OAU-002-discovery-browser-endpoints-point-at-json-api.md) |
| Type | Bug |
| Severity | Critical |
| Confidence | Confirmed (traced in code). To confirm at runtime: open the `authorization_endpoint` from `{issuer}/.well-known/openid-configuration` in a browser with valid `client_id`/`redirect_uri`/PKCE. Expected result: a JSON `{"error":"login_required",…}` page, not a login screen. |
| Mode | Both |
| Component | `internal/oauth/handler_discovery.go`, `handler_authorize.go`, `handler_session.go`, `routes.go`; consumer: `maintainerd-sdk-javascript/src/oauth.ts` |
| Standard | RFC 6749 §3.1, §4.1.1–4.1.2 (the user-agent is directed to the authorization endpoint and the response is a redirect); OIDC Discovery 1.0 §3; OIDC RP-Initiated Logout 1.0 §2–3 |

## Summary
The owner's bar is "integrate exactly like Auth0/Google/Cognito": an RP reads discovery and redirects the browser to `authorization_endpoint`. Here, that endpoint is the data-plane **JSON API**. It returns `login_required` or a JSON-wrapped `redirect_uri` and never shows a login page or issues a `302`. The real login page is the identity SPA route `/oauth/authorize`, on a different host and path that discovery never advertises. Every off-the-shelf OIDC library (oidc-client-ts, next-auth, Spring Security, passport, openid-client) fails the first redirect, and so does maintainerd's own JS SDK. The advertised `end_session_endpoint` has the same problem, and it also requires an access token the browser does not send to that host.

## Evidence
1. Discovery builds every endpoint from the API host. `internal/oauth/handler_discovery.go:29-43`:
   ```go
   issuer := config.AppPublicHostname
   AuthorizationEndpoint: issuer + "/api/v1/oauth/authorize",
   ...
   EndSessionEndpoint:    issuer + "/api/v1/oauth/end_session",
   ```
   `APP_PUBLIC_HOSTNAME` is the data-plane API host (`maintainerd-dev/.env-samples/maintainerd-auth.env:17-19`, `examples/quickstart/.env.example:26`). nginx proxies `/api/` on that host straight to `:8081` (`maintainerd-dev/nginx/local.conf:97-107`).
2. The handler only ever answers with JSON. `handler_authorize.go:133-137` (no session → `apperror.NewOAuthLoginRequired(...).WriteJSON(w)`) and `:154-156` (success → `resp.Success(w, OAuthAuthorizeResponseDTO{RedirectURI: …})`). `docs/features/oauth2-oidc.md` (Overview) confirms it: "the authorization endpoint never renders HTML — it returns JSON".
3. The browser pages live elsewhere: `web/identity/src/App.tsx:78-79` (`/authorize`, `/oauth/authorize`) and `:92-93` (`/oauth/end_session`), served on `APP_FRONTEND_IDENTITY_HOSTNAME` or `{tenant}.` subdomains. First-party apps hardcode them and bypass discovery: `web/console/src/utils/oauthFlow.ts:116-117` (`${identityBase}/authorize?…`).
4. maintainerd's own SDK follows discovery and breaks: `maintainerd-sdk-javascript/src/oauth.ts:113`, `window.location.assign(`${p.authorization_endpoint}?${params}`)`.
5. `end_session` sits behind `JWTAuthMiddleware` (`routes.go:82-84, 104-105`). The session cookies are host-only `__Host-` cookies on the identity host (`platform/cookie/cookie.go:99-113`). So a top-level navigation from an RP to the API host carries no credential and gets 401 `No valid authentication found`. Even on the identity host it gets 401 once the 15-minute access-token cookie has expired. `EndSession` never reads the auth context (`service_session.go:161-226`), so the middleware only adds failure.

## Impact / failure scenario
An external SPA on `app.customer.com` uses oidc-client-ts with `authority = https://identity-api.auth.example.com`. On login the user lands on a page of raw JSON (`{"success":false,"error":"login_required",…}`) and the integration stops. Logout via `end_session_endpoint` shows a 401 JSON page and the OP session survives. Integrators must reverse-engineer the identity SPA URL and the tenant subdomain scheme (see TOK-016).

## Root cause
The endpoints were built as backends for the hosted SPA, and discovery publishes those backends as the protocol's browser endpoints.

## Recommended fix
1. Make `GET /api/v1/oauth/authorize` a real protocol endpoint for **navigations**. When `Sec-Fetch-Mode: navigate` (or `Accept` prefers `text/html`) and the request is not the SPA's XHR, run `PrepareAuthorize` (client + exact `redirect_uri`). Then `302` to `shared.FrontendURL(identity, <client's tenant>, isSystem, "/oauth/authorize") + "?" + original query`. Before `redirect_uri` is validated, render an error page. After that, redirect errors per RFC 6749 §4.1.2.1. The SPA's XHR keeps its JSON contract. Because the target is resolved from `client_id`, this also routes RPs to the correct tenant host with one global issuer (TOK-016).
2. Alternative (less flexible): advertise the identity frontend URL as `authorization_endpoint`. This cannot be tenant-correct with one issuer, so step 1 is preferred.
3. `end_session`: drop `JWTAuthMiddleware` (unused). Accept `id_token_hint` even when expired (RP-Initiated Logout §4) and derive `client_id` from its `aud` when absent. For navigations, `302` to the identity SPA end-session page so cookies are cleared on the host that owns them, then follow `post_logout_redirect_uri`.
4. After consent or login in navigation flows, return the code via `302` to `redirect_uri`, never in a JSON body (this also closes part of TOK-001).

## Acceptance criteria
- [ ] Following discovery's `authorization_endpoint` in a browser ends on the tenant's hosted login page with the original parameters intact.
- [ ] An unknown client or unregistered `redirect_uri` shows an error page and never redirects to an unregistered URI.
- [ ] `end_session_endpoint` works by navigation from another site with only `id_token_hint` + `post_logout_redirect_uri`, including after the access-token cookie has expired.
- [ ] maintainerd-sdk-javascript login works unmodified against discovery.

## Tests to add
- Handler test: `GET /oauth/authorize` with `Sec-Fetch-Mode: navigate` returns 302 to `FrontendURL(...)/oauth/authorize?…`; a system-tenant client goes to the bare host and a regular tenant to its subdomain.
- Handler test: the XHR variant still returns the JSON contract.
- `end_session` without any cookie or Bearer, with a valid (and an expired) `id_token_hint`, returns a 302 to the registered logout URI.
- An oidc-client conformance smoke test in `tests/e2e`.

## Related
TOK-001, TOK-016. See 08-ecosystem-sdk (JS SDK relies on discovery) and 02-oauth (RP-initiated logout semantics).

## Fix 2026-11-28
Fixed under [OAU-002](../02-oauth-oidc-flows/OAU-002-discovery-browser-endpoints-point-at-json-api.md#fix-2026-11-28). Discovery now advertises the hosted login SPA (`{APP_FRONTEND_IDENTITY_HOSTNAME}/oauth/authorize`, `/oauth/end_session`) as `authorization_endpoint` / `end_session_endpoint`. The per-tenant login host is still open (ECO-002).
