# MTN-022: The root tenant's display name cannot be edited through the API

| Field | Value |
|---|---|
| Status | ✅ Done |
| Type | Bug |
| Severity | Low |
| Confidence | Likely (reported by the MTN-011 fixer; the harness names the root `system`, a reserved name) |
| Mode | Both |
| Component | `internal/tenant` update validation; the root tenant's `name` vs display fields |
| Standard | — |
| Found | Multi-tenancy work 2026-12-03 |

## Summary
The root tenant's `name` (slug) is immutable by design (MTN-011: schema trigger plus Go guard). But any root update that sends its current name back fails the reserved-name check, so platform IT cannot edit the root's display name or other mutable presentation fields.

## Recommended fix
Updating the root tenant may change only its mutable presentation fields (display name, description, branding links). Leave the slug out of the update path, or accept it when unchanged; don't run the reserved-name check against the root's own current name. Identity and status stay immutable.

## Acceptance criteria
- [ ] Root IT can change the root tenant's display name through REST and gRPC.
- [ ] Changing the root's slug, status or `is_system` is still refused (the MTN-011 tests still pass).

## Related
MTN-011, MTN-001 item 4.

## Fix 2026-12-03
The reserved-slug rule ran on every update: in `TenantUpdateRequestDTO.Validate` and at the top of `tenantService.Update`. A root tenant whose slug is reserved (e.g. `system`) could therefore not send its own name back, so its display name and description were not editable. The reserved-slug check (`validateTenantSlug`) now runs in the service **on a rename only**, for REST and gRPC alike; the DTO keeps the length and DNS-pattern rules. Renaming any tenant to a reserved slug is still refused; the root's slug, status and `is_system` stay immutable (`refuseSystemTenantChange` + schema trigger, MTN-011 walk still passes).

**Tests:** `TestTenantService_RootDisplayNameEditable` (root keeps `system` and changes its display name; root rename and status change refused; regular rename to `console` refused; failed against the previous `service_tenant.go` via `-overlay`), `TestRootTenant_EveryMutationPathRefusesIt` (real Postgres) passes.

**DB:** none.
