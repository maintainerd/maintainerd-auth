# TOK-017: CORS requires a separately registered cors_origin_uri (never derived from redirect URIs), and the same allow-list is applied to the control plane

> 🔁 **Duplicate of [TEN-012](../04-tenancy-clients-setup/TEN-012-registered-spa-needs-separate-cors-origin-redirect-uris-not-enough.md)** (lead review 2026-10-15). Fix and track on TEN-012; this ticket is kept for its additional evidence.

| Field | Value |
|---|---|
| Status | ✅ Done (fixed with TEN-012) |
| Type | Design change |
| Severity | Low |
| Confidence | Confirmed (traced in code) |
| Mode | Both |
| Component | `internal/platform/middleware/cors.go`; `internal/client/cors_origins.go`; `internal/server/router.go:42, 205, 316-335` |
| Standard | Fetch/CORS; comparable products: Auth0 "Allowed Web Origins", Google "Authorized JavaScript origins", Keycloak "Web Origins" (`+` = derive from redirect URIs) |

## Summary
**What the operator must configure today:** a browser SPA on another domain is allowed only if its origin is in `CORS_ALLOWED_ORIGINS` (env) or registered on an active client as a `cors_origin_uri`. Registered `redirect_uri` origins never count.

**Against the owner's bar** ("if the URL is registered on the client, it just works"): the model is correct and safe. It is non-credentialed, per app, honoured on the shared token host, filtered by active client and tenant, and fails closed, which matches Auth0 and Google. But it is one more list an integrator must remember. Forgetting it produces a browser-only CORS error that the server never logs.

The same middleware and registry also run on the **internal control plane**, so every tenant's registered third-party origins are reflected on the VPN-only management API, which never needs them. A comment in `cors_origins.go` still describes a credentialed first-party tier that was removed in commit `1ea61a5b`.

## Evidence
1. The allow-list sources (`cors.go:56-64`): `allowedOrigins()` (env) or `originIsRegisteredClient` → `CORSOriginResolver.refresh`, which selects only `client_uris.type = cors_origin_uri` (`cors_origins.go:151`).
2. It is mounted on both routers through `mountCommonMiddleware` (`router.go:42` internal, `:205` public, `:333`).
3. The stale comment `cors_origins.go:62-63` ("First-party surfaces keep credentialed CORS through the separate tenant-host branch") contradicts `cors.go:35-47` ("ONE TIER, NEVER CREDENTIALED").
4. Done well (keep): no `Access-Control-Allow-Credentials` on reflected origins (`cors.go:61-63`); active client and tenant filters (`cors_origins.go:157-162`); `null` origin rejected (`:191`); rate-limited miss refresh (`:107-125`).

## Impact / failure scenario
An integrator registers `redirect_uri=https://app.example.com/callback`, skips "allowed origins", and the PKCE token exchange fails in the browser with an opaque CORS error. The control plane reflects arbitrary tenants' origins (low risk because it is non-credentialed, but needless exposure).

## Root cause
Origins are modelled as an independent URI type with no derivation rule, and the CORS middleware is shared between planes.

## Recommended fix
1. Target model (keeps the security properties, meets the owner's bar): for `spa` and `native` public clients, derive allowed origins from registered redirect URIs automatically (Keycloak `+` semantics). Do it at client create/update by materialising `cors_origin_uri` rows tagged `derived=true`, so the registry stays explicit and auditable and the console shows them. Allow an explicit opt-out per client.
2. Internal router: use an env-only allow-list (`CORS_ALLOWED_ORIGINS_INTERNAL`) and stop consulting the client registry there.
3. Fix the stale comment.
4. Add the DPoP header items (TOK-012).

## Acceptance criteria
- [ ] Registering a redirect URI for an SPA client is enough for its origin to pass CORS on the public plane.
- [ ] The internal plane no longer reflects client-registered origins.
- [ ] Comments match behaviour.

## Tests to add
- Client service test: creating an SPA with redirect URIs creates derived CORS origin rows; deleting the redirect URI removes them.
- Router test: an internal-plane preflight from a registered client origin gets no `Allow-Origin`.

## Related
TOK-012. See 04-tenancy-clients-setup (client URI model).

## Re-audit 2026-11-28
Confirmed (stale comment still at `internal/client/cors_origins.go:61-63`). Small extra: registered origins are normalized to `scheme://host[:port]` but default ports are kept (`cors_origins.go:189-206`), so a registration such as `https://app.example.com:443` never matches the browser's `Origin: https://app.example.com`; the env list is compared raw (`internal/platform/middleware/cors.go:61`). Dropping default ports on both sides keeps the current per-origin, non-credentialed model.

## Fix 2026-11-28
- Redirect URI origins now count (see TEN-012), for every client type except m2m.
- Internal and management planes: `middleware.InternalCORSMiddleware` consults only `CORS_ALLOWED_ORIGINS`, never the client registry. `internal/server/router.go` passes the CORS middleware per plane to `mountCommonMiddleware`. No new env var: the existing one already serves operators, and only auth-console tokens (same-origin) are accepted on the internal API.
- Default ports dropped on both sides; env entries are compared normalized too (an env `null` no longer matches `Origin: null`).
- Stale "credentialed tier" comment removed from `cors_origins.go`.
- `DPoP` added to `Access-Control-Allow-Headers`; `Access-Control-Expose-Headers: DPoP-Nonce, WWW-Authenticate` added (TOK-012 CORS items).

Tests: `TestPrivatePlanesDoNotReflectRegisteredOrigins` (server), `TestInternalCORSMiddleware_IgnoresTheClientRegistry`, `TestCORSMiddleware_EnvOriginsCompareNormalized`, `TestCORSMiddleware_AllowsDPoP`.
