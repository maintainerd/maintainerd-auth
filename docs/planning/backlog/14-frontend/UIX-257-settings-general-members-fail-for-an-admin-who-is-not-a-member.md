# UIX-257: Settings › General fails to load the members for an admin who holds tenant:read but is not a member of the tenant, and still offers Add Member and Invite

| Field | Value |
|---|---|
| Status | ✅ Done |
| Type | Bug |
| Severity | Medium |
| Confidence | Confirmed (reproduced by Playwright, cases C-TNS-51 and C-TNS-52) |
| Mode | Both |
| Component | `web/console/src/pages/tenants/details/members/MembersSettings.tsx` (`useMemberPermissions`: `rootIT = currentTenant.is_system`), `internal/tenant/service_member.go:790-820` (`authorizeTenantManagement`: a caller on their own tenant must be a member of it) |
| Standard | The console hides what the server would refuse (UIX-009) |
| Found | QA run 2026-12-23 (`docs/qa/reports/2026-12-23-a/`, console Setup, Tenants, Tenant settings and Dashboard areas) |

## Summary
The server judges a caller who manages their own tenant by membership: `GET /tenants/<own tenant>/members` and `POST …/members` answer 403 "you do not have access to manage this tenant" to a super-admin who is not a member. The console decides what to offer from `is_system` alone, so the General tab of Settings shows a failed members list and offers Add Member and Invite, which are refused.

## Evidence
- Case C-TNS-51: a QA super-admin (all permissions, not a member of the root tenant) opens `/settings`: the Members card cannot load its list (403).
- Case C-TNS-52: Add Member in the same dialog is answered 403 and its message is shown as a toast.

## Impact / failure scenario
An operator with every permission cannot see or manage the members of the tenant they are administering, and the console does not say why.

## Recommended fix
Show the members card an explanation (or hide it) when the member list is refused, and hide Add Member and Invite unless the caller is a member who may manage; decide whether a super-admin should be allowed to manage members without a membership.

## Acceptance criteria
- [ ] A super-admin who is not a member sees either the list or a clear reason, and no controls that will be refused.
- [ ] Case C-TNS-51 passes without `knownBug`.

## Tests to add
- Console: `MembersSettings.test.tsx` with a refused list. Remove the `knownBug('UIX-257', …)` line from C-TNS-51 in `web/e2e/tests/console/tenant-settings/general.spec.ts`.

## Fix
The server judges a caller on their own tenant by membership, so `useMemberPermissions` grants root IT only on another tenant; on its own tenant the caller's member role decides. `MembersSettings` says "You are not a member of this tenant" when the list is refused (403), no longer adds the empty-list copy beside the failure, and offers no Add Member or Invite. Whether a super-admin may manage members without a membership is a server decision and stays as it is (the server is the source of truth). Vitest: `MembersSettings.test.tsx`, `useTenantMembers.test.tsx`; the marker is removed from C-TNS-51.
