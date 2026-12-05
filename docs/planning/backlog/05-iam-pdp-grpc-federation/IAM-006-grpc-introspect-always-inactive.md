# IAM-006: gRPC OAuthIntrospectionService.Introspect reports active=false for every input because it never authenticates a caller client

> 🔁 **Duplicate of [TOK-007](../01-tok-cross-domain/TOK-007-introspection-unusable-by-resource-servers.md)** (lead review 2026-10-15). Fix and track on TOK-007; this ticket is kept for its additional evidence.

| Field | Value |
|---|---|
| Status | ✅ Done |
| Type | Bug |
| Severity | High |
| Confidence | Confirmed (traced in code) |
| Mode | Both |
| Component | `internal/oauth/handler_introspect_grpc.go`, `internal/oauth/service_token.go` (Introspect, callerMayIntrospect), `internal/oauth/authentication.go` |
| Standard | RFC 7662 §2.1–2.2 |

## Summary
`Introspect` was hardened so that only an authenticated caller client may introspect tokens from its own tenant. The gRPC twin passes an empty `OAuthClientCredentials{}`. Client authentication therefore fails on its first line, and the handler maps the error to `{active:false}`. Peer services using gRPC introspection, the advertised runtime surface, are told that every valid token is inactive.

## Evidence
`internal/oauth/handler_introspect_grpc.go:18-25`
```go
result, oerr := h.svc.Introspect(ctx, OAuthIntrospectRequestDTO{
    Token:         req.GetToken(),
    TokenTypeHint: req.GetTokenTypeHint(),
}, OAuthClientCredentials{})
if oerr != nil {
    return &authv1.IntrospectResponse{Active: false}, nil
}
```
`internal/oauth/service_token.go:797-800` → `internal/oauth/authentication.go:20-23`
```go
client, oerr := authenticateOAuthClient(s.db, creds)
...
if creds.ClientID == "" {
    return nil, apperror.NewOAuthInvalidClient("client_id is required")
}
```
The interceptor admits any service token to this method with no PDP check (`internal/server/grpc_permissions.go:126`, `""`). Neither the verified caller nor its `client_id` is ever passed to the service. The unit test (`handler_introspect_grpc_test.go:34-35`) mocks `Introspect`, so it cannot catch this.

## Impact / failure scenario
Any resource server that follows plan 03 ("for high-value operations call Auth's introspection") over gRPC denies everything. Worse, a caller that ignores `active` falls back to local JWT checks and never learns about revocation. Revoked tokens look exactly like valid ones (both say inactive).

## Root cause
The REST endpoint authenticates the caller from HTTP client credentials. The gRPC path was never adapted after `callerMayIntrospect` started requiring a caller.

## Recommended fix
- Add `IntrospectAsCaller(ctx, req, callerClientIdentifier)` to `OAuthTokenService`. The gRPC handler resolves the caller from the verified token's `client_id` (`middleware.JWTClaimsFromContext(ctx).ClientID`); it is already authenticated by the interceptor. Then apply the same `callerMayIntrospect` tenant rule.
- Return `Unauthenticated` (not `active:false`) when the caller cannot be resolved, so integration bugs surface.
- Consider gating with a dedicated permission (`token:introspect`) rather than "".

## Acceptance criteria
- [ ] A same-tenant service introspecting a valid token gets `active:true` with claims.
- [ ] A cross-tenant token returns `active:false`.
- [ ] A revoked token returns `active:false`.

## Tests to add
- Handler test using the real `oauthTokenService` (sqlite or mocked DB) rather than a stubbed `Introspect`, covering same-tenant, cross-tenant and revoked cases.
- An interceptor-level test that the caller identity reaches the service.

## Related
IAM-005. Area 02 (REST introspection), area 08 (SDK consumers of introspection).

## Fix 2026-11-28 (re-check)
Already fixed on HEAD by commit edac50f7 (TOK-007): `handler_introspect_grpc.go` calls `IntrospectAsClient` with the verified caller's `client_id`, so gRPC introspection no longer reports every token inactive.
