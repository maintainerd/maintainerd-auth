# IAM-023: Errors on authorization paths are swallowed: permission-resolution failures mint permission-less m2m credentials, and PDP lookup failures look like policy denials

| Field | Value |
|---|---|
| Status | ✅ Done |
| Type | Bug |
| Severity | Low |
| Confidence | Confirmed (traced in code) |
| Mode | Both |
| Component | `internal/oauth/service_token.go` (in-flight file), `internal/iam/service_policy_bundle.go`, `internal/server/grpc_interceptors.go` |
| Standard | OWASP ASVS 4.0.3 V7.4.1 (error handling), NIST SP 800-53 AU-2 |

## Summary
Both of these fail closed, which is good, but both hide outages and mislead clients.
- `exchangeClientCredentials` discards any error from the permission resolver and issues a token without `permissions`. It logs nothing. The user path returns `server_error` for the same failure.
- `serviceAuthorizationService.Authorize` turns every bundle-resolution error (DB down, unparseable document) into `{allowed:false, reason:"principal bundle unavailable"}` without logging. The interceptor then returns it as `PermissionDenied`, a non-retryable code, instead of `Unavailable`/`Internal`.

## Evidence
`internal/oauth/service_token.go:630-637`
```go
perms, err := s.permResolver.ResolvePermissions(ctx, client.ClientID, apiAudience)
if err == nil && len(perms) > 0 {
    ...
    opts.ExtraClaims["permissions"] = perms
}
```
User path, for comparison: `service_token.go:1013-1016` (returns `server_error`).
`internal/iam/service_policy_bundle.go:101-106`
```go
bundle, _, err := s.PolicyBundle(ctx, ServiceIdentity{...})
if err != nil {
    return Decision{Allowed: false, Reason: "principal bundle unavailable"}
}
```
`internal/server/grpc_interceptors.go:296-298` maps that to `codes.PermissionDenied`.

## Impact / failure scenario
During a DB blip, machine clients cache tokens without permissions for up to the token TTL, and downstream services return 403s that look like misconfiguration. Peers that follow plan 03's "fail closed once stale" logic cannot tell a deny from an outage, and operators get no error log or metric.

## Root cause
Error branches were written for the "no grants" case and reused for "could not read grants".

## Recommended fix
- client_credentials: on resolver error return `server_error` (and log), like the user path.
- PDP: return an error type that distinguishes deny from evaluation failure. Log and meter failures. Map to `codes.Unavailable` (REST 503) while still denying.

## Acceptance criteria
- [ ] A resolver error makes the token request fail with `server_error`.
- [ ] A bundle DB error produces `Unavailable` plus a log line, while an unknown principal still produces `PermissionDenied`.

## Tests to add
- `service_token_test.go`: resolver error → `server_error`.
- `service_policy_bundle_test.go` / `grpc_interceptors_test.go`: repo error → Unavailable. Not found → PermissionDenied.

## Related
IAM-011. Area 07 (observability).

## Fix 2026-11-28
- `iam.Decision` gains `Unavailable bool` (`json:"-"`). `serviceAuthorizationService.Authorize` keeps a NotFound/Forbidden bundle error as a plain deny and marks any other error (store down, unparseable policy) `Unavailable`, with an `slog.Error`. It still denies.
- Transports: the gRPC interceptor and the gRPC `AuthorizationService.Authorize` handler return `codes.Unavailable`; REST `POST /authorize` returns 503.
- `exchangeClientCredentials`: a permission-resolver error now returns `server_error` (logged, span error) instead of a token without `permissions`, matching the user path.
- Not done: a metric (no PDP metrics exist to extend).
- Tests: `TestServiceAuthorizationService_Authorize` (repo error → Unavailable; unknown principal → plain deny), `TestGRPCInterceptors_BasicBranches/authz_outage_is_Unavailable`, `TestOAuthTokenService_Exchange_ClientCredentials/permission_resolver_error_is_server_error`. All three failed on the pre-fix code (overlay).

---
