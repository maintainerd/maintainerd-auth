# OAU-012: gRPC OAuthIntrospectionService.Introspect reports every token as inactive

> 🔁 **Duplicate of [TOK-007](../01-tok-cross-domain/TOK-007-introspection-unusable-by-resource-servers.md)** (lead review 2026-10-15). Fix and track on TOK-007; this ticket is kept for its additional evidence.

| Field | Value |
|---|---|
| Status | 🔁 Duplicate of [TOK-007](../01-tok-cross-domain/TOK-007-introspection-unusable-by-resource-servers.md) |
| Type | Bug |
| Severity | High |
| Confidence | Confirmed (traced in code) |
| Mode | Ecosystem (also Standalone if peers use gRPC) |
| Component | `internal/oauth/handler_introspect_grpc.go`, `internal/oauth/service_token.go` (`Introspect`), `internal/server/grpc.go`, `internal/server/grpc_permissions.go` |
| Standard | RFC 7662 §2 (semantics mirrored by the gRPC API) |

## Summary
The gRPC introspection handler calls the token service with an empty `OAuthClientCredentials{}`. `Introspect` begins with `authenticateOAuthClient`, which rejects an empty `client_id` with `invalid_client`; the handler maps any error to `{active:false}`. The RPC is registered and requires no permission, so every peer that introspects over gRPC is told that every token — valid or not — is inactive. The unit test mocks the service and never exercises the real path.

## Evidence
`internal/oauth/handler_introspect_grpc.go:19-27`:
```go
result, oerr := h.svc.Introspect(ctx, OAuthIntrospectRequestDTO{
    Token:         req.GetToken(),
    TokenTypeHint: req.GetTokenTypeHint(),
}, OAuthClientCredentials{})
if oerr != nil {
    return &authv1.IntrospectResponse{Active: false}, nil
}
```
`internal/oauth/service_token.go:797-800` → `internal/oauth/authentication.go:21-23`:
```go
if creds.ClientID == "" {
    return nil, apperror.NewOAuthInvalidClient("client_id is required")
}
```
Registered at `internal/server/grpc.go:223-225`; `internal/server/grpc_permissions.go:126` maps `Introspect` to `""` (no permission). `internal/oauth/handler_introspect_grpc_test.go:11-60` uses `testOAuthTokenService` stubs only.

## Impact / failure scenario
A maintainerd peer service (or SDK) calls `OAuthIntrospectionService/Introspect` with a freshly issued, valid access token → `active=false` → the peer rejects the request (or, if it fails open, introspection provides no revocation signal at all). Revoked tokens and valid tokens are indistinguishable.

## Root cause
The REST introspection contract (client-authenticated, tenant-scoped) was reused for gRPC without supplying the gRPC caller's identity.

## Recommended fix
Authenticate introspection over gRPC with the peer's existing identity (mTLS + `svc`/client token resolved by the gRPC actor interceptor) and pass the resolved caller client to a service method that skips `authenticateOAuthClient`, e.g. `IntrospectForCaller(ctx, req, caller *Client)`, keeping `callerMayIntrospect` tenant scoping. Require an explicit permission (e.g. `oauth:introspect`) in `grpc_permissions.go`. Alternative: add `client_id`/`client_assertion` fields to `IntrospectRequest` — worse, duplicates mTLS auth.

## Acceptance criteria
- [ ] A valid token from the caller's tenant introspects as `active=true` with sub/scope/client_id/exp over gRPC.
- [ ] A revoked or cross-tenant token → `active=false`.
- [ ] The RPC requires an authenticated peer with an explicit permission.

## Tests to add
- Handler test using the real `oauthTokenService` (sqlite/mocks) with a signed token → `active=true`.
- Cross-tenant and revoked token cases.

## Related
OAU-025 (HTTP introspection unreachable for resource servers). Area 05 (gRPC actor/permissions), area 08 (SDK introspection).
