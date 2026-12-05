# IAM-021: A federated workload never becomes its service principal: WIF-minted credentials carry no `svc` or `permissions`, and the principal is derived differently per endpoint

| Field | Value |
|---|---|
| Status | ✅ Done (service ID claim per IAM-016 not added) |
| Type | Design change |
| Severity | Medium |
| Confidence | Confirmed (traced in code) |
| Mode | Both |
| Component | `internal/federation/service_workload_exchange.go`, `internal/oauth/service_token.go`, `internal/server/grpc_interceptors.go`, `internal/iam/handler_authorization.go`, `internal/iam/handler_service_grpc.go` |
| Standard | plan/03 "Service-to-service auth" ("client-credentials or workload identity carrying the svc claim"); plan/auth README "workload identity replaces API keys" |

## Summary
The plan presents workload identity as an equivalent of client_credentials for machine principals. The exchange mints `sub_type=service` with `sub = client identifier`, but never sets `svc` (even when the mapped client is bound to a service). It also never resolves the client's `permissions`. Consequences:
- On gRPC, every permission-gated method evaluates `Principal: claims.Service` (= ""), so it always denies.
- `Authorize` and `GetMyPolicyBundle` fall back to `sub` (the *client identifier*) as a service *name*. They therefore evaluate whatever service happens to be named like the client identifier, which is normally none.

A federated workload cannot use the IAM model at all, and principal resolution depends on which endpoint is called.

## Evidence
No service and no permissions in WIF options. `internal/federation/service_workload_exchange.go:247-252`
```go
opts := &jwt.AccessTokenOptions{
    AccessTokenTTL: time.Duration(ttlSeconds) * time.Second,
    SubjectType:    "service",
    AMR:            []string{"wif"},
    ExtraClaims:    extraClaims,
}
```
client_credentials sets them (`internal/oauth/service_token.go:617-638`). The interceptor uses `svc` only (`grpc_interceptors.go:290-292`). The handlers fall back to `sub`. `internal/iam/handler_authorization.go:96-104`
```go
if claims.Service != "" { return claims.Service }
if claims.SubjectType == "service" { return claims.Sub }
```
Same fallback in `internal/iam/handler_service_grpc.go:91-94`.

## Impact / failure scenario
Workloads federated from Kubernetes or CI (the "no injected secret" path the orchestrator relies on, per the federation gRPC handler comment) can authenticate but cannot call any permission-gated auth RPC. They also cannot carry permissions to resource servers. The `sub` fallback is a latent confusion: a same-tenant admin who names a service after a client identifier silently grants that workload the service's policies.

## Root cause
The WIF issuer was built alongside, not on top of, the client_credentials principal logic, and the two principal-derivation helpers diverged.

## Recommended fix
- In the exchange, load the mapped client's service binding. Stamp `svc` (plus the immutable service ID per IAM-016) and resolve audience-scoped permissions with the same resolver as client_credentials (after IAM-004 makes the audience a real API).
- Use one principal derivation everywhere (`svc`/service ID only, no `sub` fallback).

## Acceptance criteria
- [ ] A WIF credential for a service-bound client passes the same gRPC PDP checks as that client's client_credentials token.
- [ ] `Authorize`, `GetMyPolicyBundle` and the interceptor resolve the same principal for any given token.

## Tests to add
- `security_workload_exchange_test.go`: service-bound client → `svc` present and `permissions` match the client_credentials output for the same audience.
- `handler_authorization*_test.go`: `sub_type=service` with empty `svc` → no principal.

## Related
IAM-004, IAM-016, IAM-019, IAM-008.

## Fix 2026-11-28
- `ExchangeWorkloadToken` now stamps `svc` with the mapped client's bound service name (`clients.service_id` → `services.name`, same tenant, not soft-deleted) and adds `permissions` from the same `ClientPermissionResolver` client_credentials uses (`internal/app` passes `newClientPermissionResolver(db)` through a new `federation.ClientPermissionResolver`). The audience passed to it is the IAM-004-verified API. A resolver error returns `server_error`, never an empty grant.
- One principal derivation: `iam.authorizationPrincipal` returns `svc` only and `serviceIdentityFromContext` (gRPC `GetMyPolicyBundle`) uses it. `sub` (a client identifier on service tokens) is no longer a fallback. Only WIF tokens had `sub_type=service` without `svc`, so client_credentials callers are unaffected.
- Note: after IAM-005, a WIF token (aud = an API) is still refused by auth's own gRPC and REST PDP. It is meant for downstream resource servers.
- Tests: `TestAuthorizationPrincipal_NoSubFallback`, `TestServiceGRPCHandler_GetMyPolicyBundle/requires_service_identity` (both failed before the fix), `TestWorkloadPrincipal` (new helper).

---
