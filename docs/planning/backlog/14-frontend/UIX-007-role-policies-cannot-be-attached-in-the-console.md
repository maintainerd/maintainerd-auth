# UIX-007: Policies can be attached to roles on the backend, but the console has no way to see or change them

| Field | Value |
|---|---|
| Status | ✅ Done |
| Type | Feature gap · Parity |
| Severity | Medium |
| Confidence | Confirmed |
| Mode | Console + backend (list endpoint) |
| Component | `web/console/src/pages/roles/details/*`, `services/api/roles/*`, `hooks/useRoles.ts`; backend `internal/iam/routes.go:178-184`, `internal/iam/handler_role.go` |
| Standard | AWS IAM role policy attachments; Keycloak role → authorization policy |
| Found | Frontend audit 2026-12-03 |

## Summary
`3fd1cbd9` (IAM-008) added `role_policies`: a policy attached to a role decides for every active user holding it. REST has `POST` and `DELETE /roles/{role}/policies/{policy}` (step-up, `role:permission:*`, system roles refused, containment applied). The console has no tab or action for it, and the backend has no endpoint to **list** a role's policies, so even a read-only view is impossible.

## Evidence
- `internal/iam/routes.go:178-184` (attach/detach only).
- `grep policies web/console/src/pages/roles web/console/src/services/api/roles web/console/src/hooks/useRoles.ts` → nothing.
- Service policies already have the pattern: `pages/policies/details/components/PolicyServicesTab.tsx`, `internal/iam/routes.go:110,228-231`.

## Impact
The new user-principal authorization model can only be configured through raw API calls, and nobody can see which policies a role carries.

## Recommended fix
1. Backend: `GET /roles/{role_uuid}/policies` (paginated, `role:read`) and `GET /policies/{policy_uuid}/roles`, mirroring `/policies/{id}/services`.
2. Console: a "Policies" tab on role details (list, attach dialog with search, detach with confirm), and a "Roles" tab on policy details next to "Services", reusing `ListingItemCard`, `ListSkeleton`, `EmptyState`.
3. Hide the attach action on system roles (the backend refuses it); explain why.
4. Surface containment refusals (IAM-002) with their message, not a generic 403.

Preserves: backend guards and containment, existing role permission UI.

## Acceptance criteria
- [ ] An admin can attach and detach a policy on a non-system role, behind step-up, and see the list.
- [ ] Policy details list the roles it is attached to.

## Tests to add
- Backend: `TestRoleHandler_ListPolicies` (9-step handler checklist).
- `RolePoliciesTab.test.tsx`, `AttachRolePolicyDialog.test.tsx`.

## Related
IAM-008, IAM-002, UIX-009, UIX-002.

## Fix 2026-12-04
- Backend: `GET /roles/{role_uuid}/policies` (`role:read`) and `GET /policies/{policy_uuid}/roles` (`policy:read`), both via `RoleHandler` (`ListPolicies`, `ListRolesByPolicy`) on `roleService` (`service_role_policy.go`) and two `RolePolicyRepository` queries. Tenant-scoped: another tenant's role/policy is not found. Also mounted under root IT's `/admin/tenants/{tenant_uuid}`. `PolicyRoute` now takes the role handler (call sites and route tests updated). OpenAPI documents both plus their admin twins; route golden regenerated (added lines only; it also picked up the admin twin of `PUT /clients/{id}/uris` that the rebase had left out). No guard lost.
- Console: role details "Policies" tab (`RolePoliciesTab`: list, attach from a policy picker, detach with confirmation; system roles read-only with the reason; actions need `role:permission:create`/`delete`); policy details "Roles" tab (`PolicyRolesTab`). Containment refusals (IAM-002) surface the backend message.
- Tests: Go `TestRoleHandler_ListPolicies`, `TestRoleHandler_ListRolesByPolicy` (401, 400, 404, success, `[]`), integration `TestRolePolicies_UserIsAPolicyPrincipal` extended (both lists, other tenant refused); vitest `RolePoliciesTab.test.tsx`.
