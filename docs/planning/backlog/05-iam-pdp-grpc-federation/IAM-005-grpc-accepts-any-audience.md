# IAM-005: The gRPC surface accepts access tokens minted for any audience, so any service that receives a peer's token can replay it against auth

| Field | Value |
|---|---|
| Status | ✅ Done |
| Type | Security |
| Severity | High |
| Confidence | Confirmed (re-audit 2026-11-28): code trace — `grpcVerifiedCaller` (`internal/server/grpc_interceptors.go:505-564`) never compares `aud`, and `jwt.ValidateTokenWithContext` only requires it to be non-empty (`internal/platform/jwt/jwt.go:1167-1169`); client_credentials sets `aud` to the requested API (`internal/oauth/service_token.go:609-616`). Runtime call not executed. |
| Mode | Both |
| Component | `internal/server/grpc_interceptors.go`, `internal/platform/jwt/jwt.go` (validateTokenClaims) |
| Standard | RFC 9068 §4; RFC 8725 §3.9; RFC 7519 §4.1.3; plan/16-security-baseline.md ("every gRPC endpoint verifies iss/aud/exp") |

## Summary
Since commit 67847723, service tokens are routinely minted with `aud` set to a *downstream* API's identifier (RFC 8707). That is how a peer service gets a token to call storage, core, and so on. Auth's own gRPC interceptor never compares `aud` against anything. The downstream service therefore receives a bearer token it can present to auth's gRPC as the caller, and inherit that caller's PDP grants. A token minted for API X can authenticate against auth even though auth is not its audience.

## Evidence
The verified-caller builder copies `aud` but never checks it. `internal/server/grpc_interceptors.go:519-545`
```go
rawClaims, err := jwt.ValidateAccessTokenWithContext(ctx, parts[1])
...
claims := &middleware.JWTClaims{
    Sub:         sub,
    Service:     stringClaim(rawClaims, "svc"),
    ...
    Audience:    stringClaim(rawClaims, "aud"),
```
`claims.Audience` has no further use in `authenticateAndAuthorizeGRPC` (`:203-312`). The shared claim validator only requires `aud` to be non-empty. `internal/platform/jwt/jwt.go:1167-1170`
```go
if aud, ok := claims["aud"].(string); !ok || strings.TrimSpace(aud) == "" {
    return errors.New("audience (aud) claim is invalid or empty")
}
```
(`ValidateAccessTokenWithContext` lives in a file I could not inspect, but it takes no expected-audience argument.)

Downstream audiences are normal. `internal/oauth/service_token.go:609-626`
```go
apiAudience, oerr := resolveRequestedAudience(s.db, client, req.Audience, req.Resource)
...
if apiAudience != "" { audience = apiAudience }
...
opts.Service = serviceName
```
Certificate binding is the only replay defence. It is opt-in per client (`grpc_interceptors.go:654-681`, `BoundCertThumbprint` returns "" when unset), and setup does not configure it for the control client (no `mtls_bound_cert_thumbprint` write in `internal/setup`).

How the attack works:
1. Core (or any service with a broad policy) gets a token with `aud = storage-api` and calls storage.
2. Storage, or anyone who compromised it, presents that bearer token to auth gRPC.
3. The PDP evaluates **core's** policies (`svc=core`, `tenant_id=system`). With mTLS on the control plane, storage's own CA-issued client certificate satisfies the transport.

## Impact / failure scenario
Confused deputy / lateral movement. The least-trusted service that ever receives a token from a powerful principal can act as that principal on auth: tenant, client and IAM provisioning for core, or user reads for any service with `user:read`. This defeats the per-service least privilege the owner wants.

## Root cause
Audience validation was treated as the resource server's job (plan 03), but auth's own gRPC surface is a resource server and never declared its identity.

## Recommended fix
- Give auth's gRPC surface a fixed audience (for example the system `auth` API identifier, or `APP_PUBLIC_HOSTNAME + "/grpc"`). Reject tokens whose `aud` differs, returning `Unauthenticated`. Have setup register this API and link the control client to it, so core requests that audience explicitly.
- Keep the REST management surface's `aud == client_id == console` rule as is.
- Make cert binding the default for setup-registered control clients (store `cnf.x5t#S256` in the token per RFC 8705, not only a per-client column).

## Acceptance criteria
- [ ] A token whose `aud` is not auth's gRPC audience is refused on every gRPC method, including the "" (unauthenticated-by-policy) ones.
- [ ] Setup provisions the audience and links the control client.
- [ ] Tests replace the synthetic `aud="auth"` tokens with the real audience.

## Tests to add
- `grpc_interceptors_test.go`: a service token with `aud=api-other` → Unauthenticated. A token with the correct audience → OK.
- `grpc_control_plane_test.go`: the end-to-end control client flow requests the gRPC audience.

## Related
IAM-004 (WIF audiences), IAM-006 (introspection). Area 01 (JWT validation and middleware chain). Area 08 (core must request the new audience).

## Fix 2026-11-28
- `grpcVerifiedCaller` (`internal/server/grpc_interceptors.go`) now refuses, with `Unauthenticated`, any access token whose `aud` is empty or differs from its `client_id`. It runs before every classified gRPC method, including the `""` (no-permission) ones.
- Chosen over a new fixed "auth gRPC" API audience: `aud == client_id` is what a client_credentials grant mints when no `audience`/`resource` is requested. That is exactly what Core's control path sends today (`AUTH_CTRL_AUDIENCE` is unset in Core and the dev stack), and it is the rule `RequireManagementClient` already applies on REST. A token minted for a downstream API (`aud=storage-api`) now fails here. No setup, DB or Core change was needed. If Core is ever configured with `AUTH_CTRL_AUDIENCE`, auth's gRPC refuses that token, which is intended.
- Not done: cert binding by default for setup-registered control clients (third bullet).
- Tests: `TestGRPCInterceptors_BasicBranches/auth_rejects_a_token_minted_for_another_audience` (failed before the fix: got OK). The synthetic `aud="auth"` test tokens now use `aud == client_id`.

---
