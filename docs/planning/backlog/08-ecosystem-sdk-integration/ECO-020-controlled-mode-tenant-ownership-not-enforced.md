# ECO-020: The controlled-mode invariant "core owns tenant lifecycle; auth's tenant management is disabled" is implemented on neither side

> 🔁 **Duplicate of [TEN-017](../04-tenancy-clients-setup/TEN-017-controlled-mode-does-not-disable-auth-tenant-management.md)** (lead review 2026-10-15). Fix and track on TEN-017; this ticket is kept for its additional evidence.

| Field | Value |
|---|---|
| Status | 🔁 Duplicate of [TEN-017](../04-tenancy-clients-setup/TEN-017-controlled-mode-does-not-disable-auth-tenant-management.md) |
| Type | Design change |
| Severity | Medium |
| Confidence | Confirmed (traced in code; also listed as an open item in plan/auth/README.md) |
| Mode | Ecosystem |
| Component | maintainerd-auth `internal/tenant/routes.go`, `internal/setup/handler_setup.go`, `web/console` tenant pages; maintainerd `internal/tenant/service.go`, `proto/maintainerd/auth/v1/tenant.proto` |
| Standard | — (platform contract: plan/05-bootstrap.md §2, plan/auth/README.md) |

## Summary
The platform contract says that in controlled mode a tenant is created in core and projected into auth and secret with the same values, and that auth's tenant-management UI and API are disabled. In code, auth gates only the REST **setup wizard** on orchestration (`refuseWhenOrchestrated`). `/api/v1/tenants` create, update, status, delete, and member routes, plus the console pages, stay fully enabled under `CONTROL_PLANE_ENABLED=true`. Core creates tenants only in its own database, and its vendored `tenant.proto` header declares the auth TenantService stubs "DELIBERATELY UNUSED". The two tenant models drift from the first tenant onward, which is the divergence the contract exists to prevent.

## Evidence
`maintainerd-auth/internal/tenant/routes.go:39-66`. Unconditional:
```go
r.With(middleware.PermissionMiddleware([]string{"tenant:create"})).Post("/", tenantHandler.Create)
r.With(middleware.PermissionMiddleware([]string{"tenant:update"}), middleware.RequireStepUp).Put("/{tenant_uuid}", tenantHandler.Update)
r.With(middleware.PermissionMiddleware([]string{"tenant:delete"}), middleware.RequireStepUp).Delete("/{tenant_uuid}", tenantHandler.Delete)
```
`maintainerd-auth/internal/setup/handler_setup.go:31-38`. `refuseWhenOrchestrated` is applied only to the setup handlers.

`maintainerd/proto/maintainerd/auth/v1/tenant.proto:13-17`:
```
// Vendored because service/api/permission/role/policy/client all import it for
// Pagination and PageMetadata. The TenantService / TenantSettingService stubs it
// also generates are DELIBERATELY UNUSED: tenants, members and tenant settings
// are auth-console administration, outside core's provisioning boundary
```
`maintainerd/internal/tenant/service.go:68` writes `s.q.CreateTenant(...)` to core's own store only. A `grep` finds no `TenantServiceClient` use in core outside setup's one-time system-tenant creation (`internal/setup/orchestrator.go:370`).

The contract: `plan/05-bootstrap.md:105-107,179-181` ("Tenant management in auth's console and secret's console is disabled"). It is recorded as open in `plan/auth/README.md` ("[ ] Tenant management disabled in controlled mode … Today tenant management is unconditionally available in every mode").

## Impact / failure scenario
In an ecosystem install, an operator creates tenant `acme` in core's console (no auth tenant exists, so `acme.identity…` login fails). Another operator creates `acme` in auth's console with different values. Suspending a tenant in core does not suspend its users' logins in auth. Integrators get inconsistent tenant hosts and "unknown client_id" style errors (ECO-002).

## Root cause
The ownership decision (2026-08-24) was documented in the plan but neither service was changed. The core proto comment still encodes the earlier "tenants are auth-console administration" decision.

## Recommended fix
- Auth: when `CONTROL_PLANE_ENABLED=true` (and `INSTANCE_ROLE=system`), make tenant create, update, status, and delete REST handlers return `403 tenant_lifecycle_owned_by_orchestrator`, and expose a capability flag the console uses to hide the tenant pages. Members stay in auth, per the contract.
- Core: project tenant create, update, and suspend into auth via the gRPC TenantService under the control client. Resolve the open delete/suspend human-gate question noted in the plan. Update the proto header comment.
- Add a drift check that compares core tenants with auth tenants.

## Acceptance criteria
- [ ] Controlled instance: `POST /api/v1/tenants` returns 403 with a clear reason, and the console hides tenant management.
- [ ] Creating or suspending a tenant in core is reflected in auth within one reconcile.

## Tests to add
- Auth route test parameterised on `CONTROL_PLANE_ENABLED`.
- Core tenant service test with a fake auth TenantService client.

## Related
ECO-002, ECO-006. Area 04 (tenancy).
