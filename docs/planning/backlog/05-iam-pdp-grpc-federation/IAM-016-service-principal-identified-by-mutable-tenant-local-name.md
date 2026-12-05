# IAM-016: Service principals are identified by a renameable, tenant-local name in `sub`/`svc`, so `(iss, sub)` collides across tenants and renames re-bind live credentials

| Field | Value |
|---|---|
| Status | ✅ Done |
| Type | Spec compliance |
| Severity | Medium |
| Confidence | Confirmed (traced in code) |
| Mode | Both |
| Component | `internal/oauth/service_token.go` (exchangeClientCredentials, in-flight file), `internal/platform/jwt/issuer.go`, `internal/iam/service_policy_bundle.go`, `internal/iam/service_service.go`, `internal/oauth/service_security_policy.go`, `internal/secpolicy/defaults_setting.go` |
| Standard | RFC 7519 §4.1.2 (sub locally unique within issuer); RFC 9068 §2.2; OIDC Core §2 |

## Summary
A service-bound client_credentials token sets `sub = svc = Service.Name`. Service names are unique **per tenant** only. Every tenant shares one issuer (`APP_PUBLIC_HOSTNAME`), so tenant A's `billing` and tenant B's `billing` produce identical `(iss, sub)`. The only disambiguator is `tenant_id`. That claim is optional: it is stamped only if the tenant's token policy lists it in `additional_access_token_claims`, which a tenant admin can edit. The PDP also resolves the principal **by name at decision time**. Renaming a service and creating a new one with the old name re-binds every live token to the new service's policies.

## Evidence
`internal/oauth/service_token.go:617-626`
```go
subject := identifier
serviceName := ""
if client.Service != nil && client.Service.Name != "" {
    subject = client.Service.Name
    serviceName = client.Service.Name
    subjectType = "service"
}
```
One issuer for all tenants (`internal/platform/jwt/issuer.go:24-29`). `tenant_id` is conditional. `internal/oauth/service_security_policy.go:96-107`
```go
for _, claim := range tokenPolicy.AdditionalAccessTokenClaims {
    switch claim {
    case "tenant_id":
        ... opts.TenantUUID = shared.TenantUUIDStringByID(...)
```
(defaults include it: `secpolicy/defaults_setting.go:57`, but it is tenant-editable.) The decision-time lookup is by name: `service_policy_bundle.go:61` `FindByNameAndTenantID(identity.ServiceName, identity.TenantID)`. Rename is allowed for non-system services (`service_service.go:264-281`).

## Impact / failure scenario
- A resource server keying ownership or ACLs on `sub` (the normal JWT practice) conflates same-named services across tenants.
- If a tenant removes `tenant_id` from its token policy, every service principal of that tenant fails the gRPC PDP (`grpc_interceptors.go:287-289`) and `/authorize` (self-inflicted outage), and RS-side tenant attribution disappears.
- `service:update` plus step-up can rename S1 `billing`→`billing-old` and create S2 `billing`. S1's live tokens (≤ token TTL) are now evaluated against S2's policies.

## Root cause
The display name doubles as the principal identifier, and the tenant binding of machine tokens is configuration, not an invariant.

## Recommended fix
- Use an immutable, globally unique subject: `sub = service UUID` (or `svc:<tenant-uuid>:<service-uuid>`). Keep `svc` as the display name, and add `svc_id`. Have the PDP resolve by `svc_id`.
- Always stamp `tenant_id` on service-principal and WIF tokens, independent of `additional_access_token_claims`.
- Refuse service renames while the service has bound clients, or accept that tokens keep pointing at the UUID.

## Acceptance criteria
- [ ] Two same-named services in different tenants mint distinct `sub` values.
- [ ] Service tokens always carry `tenant_id`.
- [ ] Renaming a service does not change which policies its existing tokens resolve to.

## Tests to add
- `service_token_test.go`: service-bound client_credentials → `sub` is a UUID and `tenant_id` is present even when the tenant policy omits it.
- `service_policy_bundle_test.go`: lookup by service ID.

## Related
IAM-002 (rename of the control service), IAM-015. Area 01 (token claims), area 04 (tenant token policy).

## Fix 2026-11-28 (not done)
Not changed: the fix is in the client_credentials and WIF mint paths. The exact change: `sub = <service UUID>` (keep `svc` = name, add `svc_id`), always stamp `tenant_id` on service and WIF tokens regardless of `additional_access_token_claims`, and have `serviceService`/`PolicyBundle` resolve by `svc_id`. IAM-002 already makes the control service `is_system` (no rename).

## Fix 2026-11-28
Commit 24152aae. A client_credentials token for a service-bound client now always carries `tenant_id` (`opts.TenantUUID`), even when the tenant's `additional_access_token_claims` omits it. WIF tokens already did (`service_workload_exchange.go`).
Test: `TestOAuthTokenService_Exchange_ClientCredentials/success with linked service principal` now runs under a token policy without `tenant_id` and asserts the claim. It fails on the old code (overlay).
Not done: `sub = <service UUID>` / `svc_id`. It changes the subject that the gRPC interceptor (`claims.Service` → `AuthzRequest.Principal`), the PDP lookup (`serviceService`/policy bundle by name), the audit interceptor and Core read. That is a cross-repo claim-contract change, so it needs an owner decision and a coordinated Core release.

**Lead decision 2026-12-03:** `sub = service UUID` is declined. RFC 9068 §2.2 makes `sub` of a client_credentials token the client identifier, and Core reads it that way. The service identity stays in its own claim (`svc`), and `tenant_id` is stamped. Nothing else is left.
