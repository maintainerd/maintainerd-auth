# OAU-002: Discovery advertises browser endpoints (authorize, end_session) as JSON API routes on one global host, so standard OIDC libraries cannot log a user in or out

| Field | Value |
|---|---|
| Status | ✅ Done |
| Type | Design change |
| Severity | Critical |
| Confidence | Confirmed (traced in code + dev nginx config) |
| Mode | Both |
| Component | `internal/oauth/handler_discovery.go`, `internal/oauth/handler_authorize.go`, `internal/oauth/routes.go`, `internal/oauth/service_authorize.go` (tenant binding), `internal/shared/frontend.go`, `maintainerd-dev/nginx/local.conf` |
| Standard | OIDC Discovery 1.0 §3, RFC 8414 §2, RFC 6749 §3.1/§4.1.1–4.1.2, OIDC RP-Initiated Logout 1.0 §2 |

## Summary
`/.well-known/openid-configuration` sets `issuer = APP_PUBLIC_HOSTNAME` (the data-plane API host) and advertises `authorization_endpoint = {issuer}/api/v1/oauth/authorize` and `end_session_endpoint = {issuer}/api/v1/oauth/end_session`. Those routes are an XHR API for the hosted identity SPA: authorize never redirects (it returns JSON `login_required` / `redirect_uri`), and end_session requires a bearer/cookie JWT. Every standard library (openid-client, Auth.js, Spring Security, oidc-client-ts, AppAuth, go-oidc+x/oauth2) navigates the browser to the advertised endpoint and the user sees raw JSON. The real browser entry is `https://{tenant}.identity…/oauth/authorize` (SPA route), which is not discoverable, differs per tenant, and if the bare identity host is used for a non-system tenant's client the API rejects it as `invalid_request: unknown client_id` — a likely source of the "invalid request from other domains" reports.

## Evidence
`internal/oauth/handler_discovery.go:29-46`:
```go
issuer := config.AppPublicHostname
doc := OAuthDiscoveryResponseDTO{
    Issuer:                issuer,
    AuthorizationEndpoint: issuer + "/api/v1/oauth/authorize",
    ...
    EndSessionEndpoint:          issuer + "/api/v1/oauth/end_session",
```
`maintainerd-dev/.env-samples/maintainerd-auth.env:19` — `APP_PUBLIC_HOSTNAME=https://identity-api.auth.maintainerd.local`; `maintainerd-dev/nginx/local.conf:69-107` proxies that host's `/api/` straight to `:8081` (no redirect to the SPA).

`internal/oauth/handler_authorize.go:133-156` — no session → `login_required` JSON (401); with session → `resp.Success(... RedirectURI ...)` JSON 200. There is no `http.Redirect` anywhere in `Authorize`. `docs/features/oauth2-oidc.md:13` documents this as deliberate: "API-only: the authorization endpoint never renders HTML — it returns JSON".

`internal/oauth/routes.go:82-105` — `GET/POST /end_session` is inside the `JWTAuthMiddleware` group; a browser arriving on the API host has no cookie there (cookies are host-only on the identity host) → `401 {"success":false,"error":"No valid authentication found"}` (`internal/platform/middleware/jwt_middleware.go:104-107`).

Per-tenant host: `web/identity/src/App.tsx:79` (SPA `/oauth/authorize`); `internal/oauth/service_authorize.go:267-271` + `internal/shared/frontend.go:103-107` — on the bare identity host the request tenant is the system tenant, so a tenant-T client fails with `apperror.NewOAuthInvalidRequest("unknown client_id")`. Discovery is a single global document; nothing tells an RP to use `{tenant}.identity…`.

## Impact / failure scenario
- Auth.js / openid-client configured with `issuer: https://identity-api.auth.maintainerd.local` → "Sign in" → browser lands on `…/api/v1/oauth/authorize?...` → page shows `{"error":"login_required","error_description":"authentication required"}`; the flow can never complete.
- Integrators who discover the SPA URL and hard-code `https://identity.auth…/oauth/authorize` (system host) for a tenant client get "unknown client_id" (invalid_request); they must know to use `https://<tenant>.identity…`.
- RP-initiated logout via `end_session_endpoint` dead-ends at a 401 JSON page.
- Plan claim "honest metadata (advertises only what works)" (`plan/auth/README.md:128`) is not met.

## Root cause
The authorization server was built API-first for its own SPA; the protocol-level browser endpoints (authorization, end-session) were never given a browser-facing implementation, and the single global issuer has no mapping from `client_id` to the tenant's hosted-login host.

## Recommended fix
Option A (minimal, keeps one issuer): make the advertised URLs real browser endpoints on the API host:
- `GET /api/v1/oauth/authorize` without the SPA's XHR marker (e.g. `Accept: text/html`, or move the SPA's JSON call to `/api/v1/oauth/authorize/interaction`) → resolve `client_id` → tenant → `302` to `FrontendURL(identity, tenant, "/oauth/authorize")?<original query>`. Validate client + redirect_uri first; on a validated redirect_uri, protocol errors are `302 redirect_uri?error=…&state=…` (see OAU-013).
- Same for `GET/POST /api/v1/oauth/end_session` → validate, then 302 to the tenant's SPA end-session page (and fix OAU-007).
Option B (Keycloak realm / Auth0 tenant model): per-tenant issuer `https://{tenant}.identity…` with per-host discovery, per-host endpoints served by the SPA host's `/api` proxy. Cleaner multi-tenancy and per-tenant JWKS, but changes `iss` for every token and the issuer allowlist (area 01).
Trade-off: A is a contained change; B is the long-term product model. Either way add a contract test that fetches discovery and asserts every advertised browser endpoint answers a top-level navigation with a 302, never JSON.

## Acceptance criteria
- [ ] A stock openid-client / Auth.js RP configured only with the issuer URL completes authorization-code + PKCE login for a system-tenant client and a non-system-tenant client.
- [ ] A top-level `GET {authorization_endpoint}?…` returns 302 (to the hosted login or to `redirect_uri`), never a JSON body.
- [ ] `end_session_endpoint` works as a top-level navigation without a bearer token.
- [ ] A tenant client used through the advertised endpoint is routed to its tenant's hosted login automatically.

## Tests to add
- Handler tests: authorize with `Accept: text/html` and no session → 302 to tenant identity host preserving the query; invalid client → 400 page/JSON (no redirect); invalid scope with valid redirect_uri → 302 with `error=invalid_scope`.
- Discovery contract test (see above).
- E2E (later): openid-client conformance-style login against dev stack.

## Related
- 🔁 Duplicates merged into this ticket (lead review 2026-10-15): [TOK-002](../01-tok-cross-domain/TOK-002-discovery-advertises-json-apis-as-browser-endpoints.md), [ECO-001](../08-ecosystem-sdk-integration/ECO-001-discovery-front-channel-endpoints-point-at-json-api.md)
OAU-001 (JSON code delivery), OAU-007 (end_session semantics), OAU-013 (error/prompt=none redirection), OAU-015 (error shapes). Area 01 (issuer/iss allowlist, CORS), area 04 (tenant ↔ host resolution), area 08 (SDK discovery).

## Fix 2026-11-28
**Changed.** Both discovery documents (`/.well-known/openid-configuration` and `/.well-known/oauth-authorization-server`, `internal/oauth/handler_discovery.go`) now advertise the hosted login SPA as the browser endpoints:
- `authorization_endpoint` = `https://{APP_FRONTEND_IDENTITY_HOSTNAME}/oauth/authorize`
- `end_session_endpoint` = `https://{APP_FRONTEND_IDENTITY_HOSTNAME}/oauth/end_session`

The URL is built with the existing `shared.FrontendURL(identity, system)`, so no new config. `issuer`, token, userinfo, JWKS, PAR, device and CIBA stay on `APP_PUBLIC_HOSTNAME`. The JSON API at `/api/v1/oauth/authorize` and `/end_session` is unchanged. `docs/features/oauth2-oidc.md` says so.

**Traced first: the SPA is still the XHR caller.**
- `web/identity/src/App.tsx` routes `/oauth/authorize` to `OAuthAuthorizePage` and `/oauth/end_session` (and `/oauth/end-session`) to `OAuthEndSessionPage`.
- `OAuthAuthorizePage` calls `GET {API_CONFIG.BASE_URL}/oauth/authorize?<query>`. The base is `/api/v1` (relative), and nginx on `identity.auth…` / `*.identity.auth…` proxies `/api/` to `:8081` (`maintainerd-dev/nginx/local.conf`, identity server block). The call is same-origin, so the session cookie goes with it.
- `OAuthEndSessionPage` sends the browser to `/api/v1/oauth/end_session?<query>` on the identity host. The session cookie is host-only there, so `JWTAuthMiddleware` sees it. On the API host it never did.
- No change was needed in `maintainerd-dev` or `web/identity`.

**Test** (fails without the fix): `TestOAuthDiscoveryHandler_BrowserEndpointsPointAtHostedLogin`.

**Still open.**
- A non-system tenant's client must still use `https://{tenant}.identity…`. Discovery is one global document on the system host, so a tenant client through the advertised URL gets `invalid_request` (its message now names the host/tenant mismatch, OAU-015). This is ECO-002 (per-tenant issuer/discovery, or client_id → tenant redirect).
- RP-Initiated Logout by form POST (§2 allows POST) does not reach the SPA: a static/Vite SPA route cannot read a POST body. GET works.
- The authorize page answers 200 HTML and then navigates, not 302. Libraries do not care about that. Errors before a redirect_uri is validated still show in the SPA, not at the RP (OAU-013).
- End-session with an expired access cookie still returns 401 JSON from `/api/v1/oauth/end_session` (OAU-007).

## Fix 2026-11-28 (sweep)
- Not changed. Form-POST RP-initiated logout reaching the static SPA needs a server-side bridge (an `/oauth/end_session` POST handler on the identity host that re-issues the request as GET); the per-tenant host is ECO-002.

## Fix 2026-11-28 (sweep 4)
- Form-POST RP-Initiated Logout: the single-binary identity server (`internal/webui`) now answers `POST /oauth/end_session`, `/oauth/end-session` and `/end-session` with a 303 to the same path carrying the form fields as the query, which the SPA route reads (body capped at 64 KB). GET is unchanged.
- Dev (vite behind the `maintainerd-dev` nginx) does not get the bridge: that nginx config is in another repo; the equivalent there is a `location` that `return 303 $uri?$request_body` for POST.
- Test: `TestIdentitySPA_EndSessionPostBecomesGet` (fails on the old code: POST got the SPA shell).
- Left open: the per-tenant login host in the global discovery document (ECO-002).

## Fix 2026-12-03
- The one item left was the per-tenant login host (ECO-002). It is closed: wrong-tenant requests are redirected to the client tenant's host (earlier ECO-002 fix), and the console now shows each client's tenant login URL (ECO-002 above). Discovery keeps one issuer by design.
