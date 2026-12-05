# IAM-009: The Authorize API accepts a `principal` field and silently answers for the caller instead

| Field | Value |
|---|---|
| Status | ✅ Done |
| Type | Security |
| Severity | Medium |
| Confidence | Confirmed (traced in code) |
| Mode | Both |
| Component | `proto/maintainerd/auth/v1/authorization.proto`, `internal/iam/handler_authorization_grpc.go`, `internal/iam/handler_authorization.go`, `internal/iam/policy_evaluator.go` (AuthzRequest) |
| Standard | OWASP ASVS 4.0.3 V13.1.x (API contract); CWE-441 (confused deputy) |

## Summary
`AuthorizeRequest` declares `principal = 1`, and the REST `AuthzRequest` decodes `principal` and `tenant_id`. Both transports drop those values and evaluate the **caller's** policies. No error and no echo of the evaluated principal comes back. A resource server that does the natural thing (put its caller's identity in `principal`) receives a decision about itself. Resource servers usually hold broad grants, so that decision is often "allowed".

## Evidence
The proto advertises the field. `proto/maintainerd/auth/v1/authorization.proto:11-15`
```proto
message AuthorizeRequest {
  string principal = 1;
  string action = 2;
  string resource = 3;
}
```
The gRPC handler never reads `req.GetPrincipal()`. `internal/iam/handler_authorization_grpc.go:35, 58-63`
```go
principal := authorizationPrincipal(claims)
...
decision := h.authorizationService.Authorize(ctx, AuthzRequest{Principal: principal, Action: req.GetAction(), ...})
```
REST overwrites the decoded body field. `internal/iam/handler_authorization.go:74-75`
```go
req.Principal = authorizationPrincipal(claims)
req.TenantID = claims.TenantID
```
`AuthorizeResponse` has only `allowed` and `reason` (`authorization.proto:17-20`), so the caller cannot detect the substitution. No sibling repo calls it today (`grep AuthorizeRequest` across the sibling repos: no hits). That makes this a latent hazard rather than live exploitation.

## Impact / failure scenario
Storage (holding `storage:*`) receives a request from billing and calls `Authorize{principal:"billing", action:"storage:DeleteObject", resource:...}`. It gets `allowed:true` because storage itself may delete. The request is executed with storage's authority on billing's behalf, which is a confused deputy.

## Root cause
The principal field was disabled (correctly) as a mass-assignment fix, but was left in the contract instead of being rejected or removed.

## Recommended fix
- Immediately: if `principal` is non-empty and differs from the caller principal, return `InvalidArgument` ("delegated decisions are not supported"), and 400 on REST. Mark the proto field `reserved` / `[deprecated=true]` until IAM-008 lands.
- Add `evaluated_principal` and `policy_version` to `AuthorizeResponse` so callers can verify what was decided.

## Acceptance criteria
- [ ] A request naming a different principal fails loudly on both transports.
- [ ] The response states which principal was evaluated.

## Tests to add
- `handler_authorization_grpc_test.go` / `handler_authorization_test.go`: principal set to another service → InvalidArgument / 400. Principal equal to the caller or empty → evaluated.

## Related
IAM-008 (proper delegated decisions). Area 08 (SDK must not expose `principal` until supported).

## Fix 2026-11-28
Commit 1c9843b5. gRPC `Authorize` returns `INVALID_ARGUMENT`, and REST `/authorize` returns 400, when the request names a `principal` (or REST `tenant_id`) other than the caller's. The caller's own values, or none, are evaluated as before. The proto field is documented as "leave empty" (comment only; `authorization.pb.go` carries the same comment, with no wire change).
- Tests: `TestAuthorizationGRPCHandler_Authorize` (impersonated principal → InvalidArgument), `TestAuthorizationHandler_Authorize/refuses_a_principal_or_tenant_in_the_body_that_is_not_the_caller` and `.../accepts_the_caller's_own_principal_and_tenant_in_the_body`. They fail on the old handlers (overlay). No sibling repo sends `principal` (grepped).
- Not done: `evaluated_principal` / `policy_version` in `AuthorizeResponse`. That needs a proto addition, which can come with IAM-008.
