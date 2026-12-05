# ECO-016: The console's "Allowed Origins" field does nothing; only the separate "CORS Origins" list grants CORS, the CORS header allow-list is narrow, and the docs still describe the old credentialed per-tenant model

> 🔁 **Duplicate of [TEN-022](../04-tenancy-clients-setup/TEN-022-origin-uri-and-login-uri-accepted-but-never-enforced.md)** (lead review 2026-10-15). Fix and track on TEN-022; this ticket is kept for its additional evidence.

| Field | Value |
|---|---|
| Status | 🔁 Duplicate of [TEN-022](../04-tenancy-clients-setup/TEN-022-origin-uri-and-login-uri-accepted-but-never-enforced.md) |
| Type | Bug · Docs |
| Severity | Medium |
| Confidence | Confirmed (traced in code) |
| Mode | Both |
| Component | maintainerd-auth `web/console/src/pages/clients/details/components/ClientUris.tsx`, `internal/client/cors_origins.go`, `internal/platform/middleware/cors.go`, `internal/setup/seeder/007_client_uri.go`, `docs/features/clients.md` |
| Standard | Fetch spec (CORS preflight); RFC 9449 §4.1 (`DPoP` request header) |

## Summary
A SPA developer registering `https://app.other-domain.com` sees two origin lists on a SPA client: **"Allowed Origins — Browser origins allowed to call this client"** (`origin_uri`) and **"CORS Origins — Origins allowed for cross-origin authentication"** (`cors_origin_uri`). The first is the natural pick, and the Auth0 equivalent is "Allowed Web Origins". It is never read at request time. Only `cors_origin_uri` reaches the CORS resolver. Registering the origin in the wrong list makes the token exchange fail in the browser with a CORS error and nothing in the server log. In addition, `Access-Control-Allow-Headers` is a fixed short list that omits `DPoP` and `Cache-Control` (core had to strip `Cache-Control` from its token exchange, commit `338198f`). `docs/features/clients.md` still says `cors_origin_uri` grants *credentialed*, *tenant-scoped* CORS, while the code now does uncredentialed, deployment-wide CORS.

## Evidence
`maintainerd-auth/web/console/src/pages/clients/details/components/ClientUris.tsx:16-26`:
```ts
"origin_uri": "Allowed Origins",
"cors_origin_uri": "CORS Origins",
"origin_uri": "Browser origins allowed to call this client.",
"cors_origin_uri": "Origins allowed for cross-origin authentication.",
```
`maintainerd-auth/internal/client/cors_origins.go:151`: `Where("client_uris.type = ?", shared.ClientURITypeCORSOrigin)`. This is the only runtime reader of client origins. A `grep` for `ClientURITypeOrigin` finds only validation (`validation_client.go:145`) and the seeder (`internal/setup/seeder/007_client_uri.go:31,37`).

`maintainerd-auth/internal/platform/middleware/cors.go:67`:
```go
w.Header().Set("Access-Control-Allow-Headers", "Authorization, Content-Type, X-CSRF-Token, X-Request-ID, X-Session-ID, X-Token-Delivery")
```
There is no `DPoP`, no `Cache-Control`, and no `Access-Control-Expose-Headers` (so `DPoP-Nonce` and `WWW-Authenticate` are unreadable).

`maintainerd/` commit `338198f` ("keep the token exchange a CORS-simple request … the authorization server does not list Cache-Control in Access-Control-Allow-Headers. The preflight failed, the POST was never sent").

`maintainerd-auth/docs/features/clients.md:99,169`: "per-tenant `cors_origin_uri` allow-list", "grant credentialed cross-origin access **scoped to the registering tenant only**". This contradicts `cors.go:36-45` ("ONE TIER, NEVER CREDENTIALED") and `cors_origins.go:31-67` ("deployment-wide").

## Impact / failure scenario
This is the owner's "fighting CORS". The redirect leg works (navigations are not CORS-checked), then `fetch(token_endpoint)` fails with "No 'Access-Control-Allow-Origin' header". A DPoP-enabled SPA (oidc-client-ts v3 `dpop` option) fails preflight on every request.

## Root cause
The URI-type vocabulary (`origin_uri` vs `cors_origin_uri`) predates the CORS resolver and was never consolidated. The CORS header list was hand-tuned for first-party apps.

## Recommended fix
- Treat `origin_uri` and `cors_origin_uri` as one concept. Read both in `CORSOriginResolver.refresh`, or migrate `origin_uri` rows into `cors_origin_uri` and remove the type (create-only migration rule: edit migration 020 pre-release). Show a single "Allowed Web Origins" field.
- Auto-derive the origin of each registered `https` `redirect_uri` for SPA clients, with an opt-out. This is what most integrators expect.
- Reflect `Access-Control-Request-Headers` (bounded allow-list including `DPoP`, `Cache-Control`, `Pragma`) and add `Access-Control-Expose-Headers: DPoP-Nonce, WWW-Authenticate`.
- Fix `clients.md`.

## Acceptance criteria
- [ ] An origin registered in either list (or derived from a redirect URI) passes CORS on `/token`, `/userinfo`, `/revoke`, and discovery.
- [ ] A preflight with `Access-Control-Request-Headers: dpop, content-type` succeeds.
- [ ] The docs describe the uncredentialed, deployment-wide model.

## Tests to add
- `cors_registered_test.go`: an `origin_uri` row (or a derived redirect origin) allows CORS, and a DPoP header preflight succeeds.

## Related
ECO-014. Area 01 (CORS internals), area 04 (client URI model).
