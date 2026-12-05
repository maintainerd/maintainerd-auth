# OAU-025: Token introspection is unusable by resource servers: control-plane only, gated by an end-user JWT, and not discoverable

> 🔁 **Duplicate of [TOK-007](../01-tok-cross-domain/TOK-007-introspection-unusable-by-resource-servers.md)** (lead review 2026-10-15). Fix and track on TOK-007; this ticket is kept for its additional evidence.

| Field | Value |
|---|---|
| Status | 🔁 Duplicate of [TOK-007](../01-tok-cross-domain/TOK-007-introspection-unusable-by-resource-servers.md) |
| Type | Design change |
| Severity | Medium |
| Confidence | Confirmed (traced in code) |
| Mode | Both |
| Component | `internal/oauth/routes.go` (`OAuthInternalRouteWithRegistration`), `internal/oauth/handler_token.go` (`Introspect`), `internal/oauth/handler_discovery.go` |
| Standard | RFC 7662 §2.1 (protected resource authenticates to the introspection endpoint, e.g. with client credentials), RFC 8414 `introspection_endpoint` |

## Summary
`POST /oauth/introspect` is mounted only on the VPN-only control plane and sits behind `JWTAuthMiddleware` + `UserContextMiddleware`, so a caller must present an **end-user** access token in addition to client credentials. A resource server (an API registered as a client) has no user token and usually no access to the control plane, and discovery deliberately omits `introspection_endpoint`. The maintainerd SDKs expect to find `introspection_endpoint` via discovery and authenticate with client credentials, so their introspection helpers cannot work. This is a documented deliberate decision ("management-plane only"), but it removes the only revocation-aware validation path for third-party APIs.

## Evidence
`internal/oauth/routes.go:229-236`:
```go
r.Route("/oauth", func(r chi.Router) {
    r.Use(middleware.JWTAuthMiddleware)
    r.Use(middleware.UserContextMiddleware(userService, appCache))
    ...
    r.Post("/introspect", tokenHandler.Introspect)
```
`internal/oauth/handler_token.go:180-212` additionally requires client credentials. `internal/oauth/handler_discovery.go:38-42` omits the endpoint. `plan/auth/README.md` ("management-plane only, deliberate"). SDK expectations: `maintainerd-sdk/auth/introspect.go:43-60`, `maintainerd-sdk-javascript/src/introspect.ts:7-32` (endpoint from discovery, client-authenticated POST).

## Impact / failure scenario
A partner API wants to reject revoked access tokens (RFC 7009 revocation is only visible via the Redis JTI deny-list inside this server) → there is no reachable, client-authenticated endpoint; the SDK `Introspect` call fails. Combined with OAU-012, neither REST nor gRPC introspection works for resource servers.

## Root cause
Introspection was scoped as an admin tool instead of a resource-server protocol endpoint; the blast-radius concern was addressed by hiding the endpoint rather than by authorizing callers.

## Recommended fix
Mount a public `POST /api/v1/oauth/introspect` that authenticates the **calling client** (all methods incl. `private_key_jwt`, OAU-017), requires an explicit per-client capability (e.g. `can_introspect` or a client permission), keeps the tenant scoping in `callerMayIntrospect`, is rate-limited per client, and is advertised as `introspection_endpoint` with `introspection_endpoint_auth_methods_supported`. Keep the control-plane route for operators if desired. Trade-off: larger public surface vs. a standard revocation-aware validation path; mitigated by capability gating.

## Acceptance criteria
- [ ] A resource-server client with the capability can introspect a same-tenant token using only its client credentials on the public host.
- [ ] A client without the capability gets `401/403 invalid_client`/`unauthorized_client`.
- [ ] Discovery advertises the endpoint and its auth methods.

## Tests to add
- Handler tests: capability present/absent; cross-tenant token → `active=false`; revoked token → `active=false`.

## Related
OAU-012 (gRPC introspection always inactive), OAU-017 (client auth methods). Area 08 (SDK introspection).
