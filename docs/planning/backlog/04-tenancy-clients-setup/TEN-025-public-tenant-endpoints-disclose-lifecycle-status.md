# TEN-025: Unauthenticated tenant lookups return each tenant's lifecycle status, which the tenant-status gate deliberately keeps from anonymous callers

| Field | Value |
|---|---|
| Status | ✅ Done |
| Type | Best practice |
| Severity | Low |
| Confidence | Confirmed (traced in code) |
| Mode | Both |
| Component | `internal/tenant/handler_tenant.go` (`GetDefault`, `getBootstrap`, `GetByName`, `toPublicResponse`), `internal/tenant/types.go`, `internal/platform/middleware/tenant_status.go` |
| Standard | OWASP ASVS 5.0 V8.3 / V14.2 (least disclosure of non-public data) |

## Summary
The pre-auth tenant gate answers every non-active tenant with the same generic message, "Deliberately does not distinguish suspended from inactive or unknown … the distinction would disclose tenant lifecycle state to anonymous callers." Yet the public, unauthenticated `GET /api/v1/tenant/{name}` and `GET /api/v1/tenant?domain=…` (both ports) return `status` (`active`/`inactive`/`suspended`/`pending`) and `is_system` for any tenant slug. Anyone can enumerate tenant slugs and learn which customers are suspended or not yet onboarded.

## Evidence
`internal/platform/middleware/tenant_status.go:67-70`:
```go
// Deliberately does not distinguish suspended from inactive or unknown: the
// end user cannot act on the difference, and the distinction would disclose
// tenant lifecycle state to anonymous callers.
```
`internal/tenant/handler_tenant.go:377-384` (`toPublicResponse`) and `:253-261` (`getBootstrap`) copy `tenant.Status` and `tenant.IsSystem` into the public DTOs (`internal/tenant/types.go:28-38`, `:81-88`). Routes: `internal/tenant/routes.go:11-18` (public port) and `:30-37` (internal port, unauthenticated).

## Impact / failure scenario
Low: tenant slugs are already visible as subdomains. Still, a competitor or attacker can confirm a specific customer is suspended (business-sensitive), or find `pending` tenants that have no owner yet, which are the targets of TEN-009-style pre-registration.

## Root cause
The public DTO mirrors the internal tenant record instead of a minimal login-page projection.

## Recommended fix
Remove `status` (and `is_system`, unless the identity app needs it) from the public tenant/bootstrap DTOs. If the hosted UI needs to show "organization unavailable", return a boolean `available` that does not say why. Check the identity app's use of the field first.

## Acceptance criteria
- [ ] Public tenant and bootstrap responses no longer include `status`; the hosted login still renders correctly for active tenants and shows the generic message for unavailable ones.

## Tests to add
- Handler test asserting the public DTO JSON has no `status` key.

## Related
TEN-001, TEN-009.

## Fix 2026-11-28
Commit 47372b03. `status` is removed from `TenantPublicResponseDTO` (`GET /tenant/{name}`) and `TenantBootstrapTenantDTO` (`GET /tenant?domain=`). `is_system` is kept, because the identity SPA maps it. The identity SPA never read `status`. Its `TenantEntity.status` is now optional, and the bootstrap type/fixture drop it (not type-checked here: no npm).
- Test: `TestTenantHandler_PublicResponsesOmitStatus`. It fails without the fix.
