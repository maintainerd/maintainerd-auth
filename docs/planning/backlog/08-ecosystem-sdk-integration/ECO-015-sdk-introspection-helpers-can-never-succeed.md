# ECO-015: The SDKs' introspection helpers can never succeed against auth: the endpoint is not in discovery, sits on the VPN-only port, and requires a user bearer instead of client authentication

| Field | Value |
|---|---|
| Status | ✅ Done |
| Type | Bug · Docs |
| Severity | Medium |
| Confidence | Confirmed (traced in code) |
| Mode | Both |
| Component | maintainerd-sdk `auth/introspect.go`, `auth/discovery.go`; maintainerd-sdk-javascript `src/introspect.ts`, `docs/token-verification.md`; maintainerd-auth `internal/oauth/routes.go`, `handler_discovery.go` |
| Standard | RFC 7662 §2.1 (protected resource authenticates to the introspection endpoint, typically with client credentials) |

## Summary
Both SDKs ship RFC 7662 `introspect()` helpers. Their docs tell developers to read `introspection_endpoint` from discovery and authenticate with client id and secret. Auth deliberately omits `introspection_endpoint` from discovery, mounts `/oauth/introspect` only on the internal :8080 control plane, and wraps it in `JWTAuthMiddleware` + `UserContextMiddleware`, which demand a **user** access token (or console cookie). A resource server's HTTP Basic or `client_secret` body is rejected with 401 before the handler runs. The JS docs example (`oidc.introspection_endpoint!`) passes `undefined` to `fetch`.

## Evidence
`maintainerd-auth/internal/oauth/handler_discovery.go:38-42`: `introspection_endpoint is deliberately omitted`.

`maintainerd-auth/internal/oauth/routes.go:230-236`:
```go
r.Route("/oauth", func(r chi.Router) {
    r.Use(middleware.JWTAuthMiddleware)
    r.Use(middleware.UserContextMiddleware(userService, appCache))
    ...
    r.Post("/introspect", tokenHandler.Introspect)
```
`maintainerd-auth/internal/platform/middleware/jwt_middleware.go:82-107` recognises only `Bearer`/`DPoP` schemes or auth cookies. `Authorization: Basic …` leads to "No valid authentication found".

`maintainerd-sdk/auth/introspect.go:44,66-68` (`IntrospectionEndpoint // from auth.Discover`, `req.SetBasicAuth(cfg.ClientID, cfg.ClientSecret)`). `maintainerd-sdk-javascript/src/introspect.ts:30-36` (`client_secret` in the body, no bearer).

`maintainerd-sdk-javascript/docs/token-verification.md:212-223`:
```ts
const info = await introspect(token, {
  introspectionEndpoint: oidc.introspection_endpoint!,
  clientId: process.env.CLIENT_ID!, clientSecret: process.env.CLIENT_SECRET!,
})
```
Plan intent: `plan/auth/README.md` "Token introspection (RFC 7662) — REST + gRPC; management-plane only, deliberate."

## Impact / failure scenario
Integrators who need real-time revocation (which the docs recommend "for high-value operations") always get 401, or `TypeError: Failed to parse URL from undefined`. They are told an AS feature exists that is unreachable for them.

## Root cause
The SDKs were written for a generic RFC 7662 AS. The server's deliberate management-plane restriction was not reflected.

## Recommended fix
Choose one:
- (a) Keep introspection internal: remove `introspect()`/`Introspect()` from the public SDKs (or mark them "management-plane only, requires an admin bearer"), and fix the docs to point at local verification plus short TTLs and revocation webhooks.
- (b) Expose a public, client-authenticated introspection endpoint (RFC 7662 §2.1, resource-server clients only, tenant-scoped like `callerMayIntrospect`), advertise it in discovery, and keep the SDK.
- Either way, have `discover()` fail fast with a typed error when an endpoint the caller needs is absent.

## Acceptance criteria
- [ ] Either an SDK `introspect()` call with RS client credentials returns `active:true` for a live token, or the helper no longer exists in the public API.
- [ ] No doc example dereferences an endpoint discovery does not advertise.

## Tests to add
- A contract test (compose) for whichever option is chosen.

## Related
ECO-027 (contract tests). Area 02 (introspection surface).

## Re-audit 2026-11-28
Re-confirmed: `maintainerd-auth/internal/oauth/handler_discovery.go:38-42` still omits `introspection_endpoint` on purpose. Go `auth/introspect.go:44` ("from auth.Discover") and JS `docs/token-verification.md` (`oidc.introspection_endpoint!`) still point integrators at it, so `Introspect` returns its "requires IntrospectionEndpoint" error (`introspect.go:52`) and JS `introspect()` fetches `undefined`.

## Fix 2026-12-02
Option (b) landed in maintainerd-auth main (TOK-007): discovery advertises `introspection_endpoint` = `{issuer}/api/v1/oauth/introspect`, mounted on the public router and authenticated by client authentication alone (`routes.go:162-165`, `handler_discovery.go:50,102`; Basic or `client_secret` in the body, via `extractClientCredentials`).
- SDKs checked against it, no code change needed: Go `auth.Introspect` sends HTTP Basic, JS `introspect()` sends `client_id`/`client_secret` in the body; both read the endpoint from discovery, which now carries it.
- JS `docs/token-verification.md`: the introspection example now says where the endpoint is and that the caller must be a confidential client of the same tenant.
- Tests: none new (no SDK code changed). A live contract test stays with ECO-027.
