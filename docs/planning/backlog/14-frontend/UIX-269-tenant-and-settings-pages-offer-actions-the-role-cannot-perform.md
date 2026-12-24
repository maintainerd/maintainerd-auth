# UIX-269: The Tenants and Tenant settings pages offer write actions to a role that holds only the read permission

| Field | Value |
|---|---|
| Status | ✅ Done |
| Type | Bug |
| Severity | Medium |
| Confidence | Confirmed (reproduced by Playwright, cases C-TEN-121 and C-TNS-63) |
| Mode | Both |
| Component | `web/console/src/pages/tenants/components/TenantActions.tsx`, `pages/tenants/details/components/TenantHeader.tsx` (Edit and ⋮ menu), `pages/tenants/details/members/MembersSettings.tsx` (`useMemberPermissions` keys on `is_system`, not on a permission), `pages/tenant-settings/components/SettingsPanels.tsx` (Save Changes) |
| Standard | The console hides what the server would refuse (UIX-009, UIX-233) |
| Found | QA run 2026-12-23 (`docs/qa/reports/2026-12-23-a/`, console Setup, Tenants, Tenant settings and Dashboard areas) |

## Summary
UIX-233 hid role and client actions from a caller whose role cannot perform them. The same class remains on two more areas: a `tenant:read` admin sees Edit Tenant, status actions and Delete Tenant in the row menu, Edit and the ⋮ menu in the details header, and Add Member, Invite and the member menus on the Members tab; a `tenant-setting:read` admin sees Save Changes on all three settings panels. The server answers 403 to every one of those writes (C-TEN-122 and C-TNS-64).

## Evidence
- C-TEN-121: a role with `tenant:read` and `user:read` opens `/tenants`: the row menu lists more than View Details; the details header shows Edit and the ⋮ menu; the Members tab shows Add Member and Invite.
- C-TNS-63: a role with `tenant-setting:read` and `tenant:read` sees Save Changes on Rate Limits and Add Member / Invite on General.
- C-TEN-122 and C-TNS-64: every one of those writes from that browser is answered 403 and changes nothing.

## Impact / failure scenario
A read-only operator is offered controls that fail with a 403 toast.

## Recommended fix
Gate each control with `useCan` (`tenant:update`, `tenant:delete`, `tenant-setting:update`), as the role and client pages do; make `useMemberPermissions` require `tenant:update` as well as the member role.

## Acceptance criteria
- [ ] A read-only role is offered none of those controls.
- [ ] Cases C-TEN-121 and C-TNS-63 pass without `knownBug`.

## Tests to add
- Console: a test per component with a read-only permission set. Remove the `knownBug('UIX-269', …)` lines from C-TEN-121 (`tenants/access.spec.ts`) and C-TNS-63 (`tenant-settings/general.spec.ts`).

## Fix
The row menu, the details header and the member controls follow `useCan`: Edit and status actions need `tenant:update`, Delete needs `tenant:delete`, `useMemberPermissions` also needs `tenant:update`, and the settings panels show no Save Changes (and disable their fields) without `tenant-setting:update`. The two new permissions are part of the test admin's permission set. Vitest: `TenantActions`, `TenantHeader`, `useTenantMembers` and `SettingsPanels` tests; the markers are removed from C-TEN-121 and C-TNS-63.
