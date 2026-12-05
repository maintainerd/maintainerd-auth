# TEN-007: gRPC `UpdateTenant` accepts a `status` change without the step-up gate that `SetTenantStatus` requires, so an M2M credential can suspend any tenant, including the system tenant

| Field | Value |
|---|---|
| Status | ✅ Done |
| Type | Security |
| Severity | Medium |
| Confidence | Confirmed (traced in code) |
| Mode | Ecosystem (gRPC control plane) |
| Component | `internal/server/grpc_permissions.go`, `internal/tenant/handler_tenant_grpc.go` (`UpdateTenant`, `grpcAuthorizeTenantManagement`), `internal/tenant/service_tenant.go` (`Update`) |
| Standard | plan/auth/README.md "Deliberate human-only gates"; OWASP ASVS 5.0 V8.2 |

## Summary
Suspending a tenant is meant to be a human-only action: it requires `acr=2` step-up or a signed `on_behalf_of` actor, "claims an M2M token can never carry". Over gRPC, `SetTenantStatus` is in the step-up list, but `UpdateTenant` is not, and it takes a required `status` field that it passes straight to the service. A system-tenant service principal holding `tenant:update` (core's control client) can therefore suspend or deactivate any tenant, or the system tenant itself (TEN-004), and rename its slug, with a bare client_credentials token. The REST route closed exactly this gap with step-up on `PUT /tenants/{uuid}`; the gRPC surface did not get the same fix.

## Evidence
`internal/server/grpc_permissions.go:32-33, 136-139`:
```go
grpcMethod(authv1.TenantService_ServiceDesc.ServiceName, "UpdateTenant"):           "tenant:update",
grpcMethod(authv1.TenantService_ServiceDesc.ServiceName, "SetTenantStatus"):        "tenant:update",
...
var grpcStepUpMethods = map[string]struct{}{
	grpcMethod(authv1.TenantService_ServiceDesc.ServiceName, "SetTenantStatus"):       {},
	grpcMethod(authv1.TenantService_ServiceDesc.ServiceName, "DeleteTenant"):          {},
```
`UpdateTenant` is absent from both `grpcStepUpMethods` and `grpcActorRequiredMethods` (`:136-171`).

`internal/tenant/handler_tenant_grpc.go:244-269` — `UpdateTenant` passes `req.GetStatus()` through to `tenantService.Update`, after `grpcAuthorizeTenantManagement` returned nil for any system-tenant principal (`:66-74`).

`internal/tenant/routes.go:55-63` — the REST side documents the same bypass and fixes it:
> "Step-up here too, not only on /status: TenantUpdateRequestDTO carries a required `status` that Update passes straight through, so without this an acr=1 session could suspend a tenant via the combined route"

plan/auth/README.md:213 and plan/05-bootstrap.md:207 state that an orchestrator credential cannot suspend a tenant.

## Impact / failure scenario
A leaked or mis-scoped core control token (or a bug in core) suspends every tenant of the deployment, or the system tenant, which also reopens setup (TEN-004). There is no human in the loop and no step-up. The documented security boundary between "orchestrator wiring" and "human-only destructive lifecycle actions" does not hold.

## Root cause
Status is writable through two RPCs, and the step-up classification was applied per method name, not per field being changed.

## Recommended fix
- Make `UpdateTenant` reject a `status` that differs from the stored value (status changes go only through `SetTenantStatus`), or add `UpdateTenant` to `grpcStepUpMethods`.
- The first option keeps core able to update display fields (allowed by the boundary) while lifecycle stays gated.
- Apply the same field-level rule in the service (`tenantService.Update`), so a future transport cannot reintroduce it.
- If the "core suspends tenants in controlled mode" question (plan "Known gap") is resolved in favour of core, do it explicitly with a dedicated permission, not through this side door.

## Acceptance criteria
- [ ] gRPC `UpdateTenant` with a changed `status` from a service token returns `PermissionDenied`/`InvalidArgument`.
- [ ] gRPC `UpdateTenant` changing only display name/description still succeeds for core.
- [ ] `grpc_control_policy_coverage_test.go` (or a sibling) asserts that no RPC can change tenant status without step-up.

## Tests to add
- Interceptor/handler test: service-principal token, `UpdateTenant{status:"suspended"}` → denied; same with unchanged status → OK.
- Service test: `tenantService.Update` refuses a status change unless called through the status path.

## Related
TEN-004 (system-tenant status reopens setup), TEN-003, TEN-017. IAM/gRPC area: control-policy coverage tests.

## Fix 2026-11-28
Commit 6949b895. `tenantService.Update` refuses a `status` that differs from the stored one ("change a tenant's status through the status endpoint"). gRPC `UpdateTenant`, which has no step-up or actor gate, can therefore no longer suspend or deactivate a tenant, and no future transport can either, because the rule sits in the service. Lifecycle changes go only through `SetStatusByUUID` (REST `PUT /tenants/{uuid}/status` with step-up; gRPC `SetTenantStatus`, which is in `grpcStepUpMethods`). Display name and description stay updatable over gRPC. The console already changes status from the tenant actions menu; its edit form now disables the status field when editing (`web/console/src/pages/tenants/form/TenantAddOrUpdateForm.tsx`).
- Test: `TestTenantService_Update/status_change_is_refused`. It fails without the fix. The Update fixtures now carry `Status: "active"`.
- Left: renaming the slug over gRPC is still allowed (TEN-003, product decision).
