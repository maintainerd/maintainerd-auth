# UIX-008: Tenant pages ignore the owner/member rules and root-tenant immutability: actions the backend refuses are offered, and the root display name cannot be saved

| Field | Value |
|---|---|
| Status | ✅ Done |
| Type | Parity · UX |
| Severity | Medium |
| Confidence | Confirmed (traced in code) |
| Mode | Console |
| Component | `web/console/src/pages/tenants/components/TenantActions.tsx`, `pages/tenants/form/TenantAddOrUpdateForm.tsx`, `pages/settings/components/{MembersSettings,MemberItem,AddMemberDialog,TransferOwnershipDialog}.tsx`, `services/api/tenants/members.ts` |
| Standard | Least surprise: offer only actions the caller may take (backend still enforces) |
| Found | Frontend audit 2026-12-03 |

## Summary
Backend rules since `7c506280` (TEN-003), MTN-011 and MTN-004:
- only the tenant **owner** (or root IT) renames, changes status, changes member roles and transfers ownership; members may edit display name and description;
- the **root tenant**'s slug, status and `is_system` never change, and it cannot be deleted;
- transfer goes to an **active** member; removing a member deactivates their tenant account and ends its sessions;
- a rename moves the system clients to the new slug's hosts (TEN-005).

The console does not know the viewer's member role, so it offers every action to everyone and learns from a 403. It offers suspend, deactivate and delete on the root tenant. It re-sends `name` on every edit, which the backend refuses for the root (MTN-022), so root IT cannot change the root display name. It never says that a rename moved the console to a new URL.

## Evidence
- Root tenant gets status and delete actions: `pages/tenants/components/TenantActions.tsx:107-160` (no `is_system` check; only `controlled` is checked at `:122,161`).
- Edit always sends `name` and `status`: `pages/tenants/form/TenantAddOrUpdateForm.tsx:136-141`; name disabled for the root at `:273`.
- Transfer offered on the owner row regardless of who is looking: `pages/settings/components/MembersSettings.tsx:158-169`; no `onUpdateRole` is ever passed (`MemberItem.tsx:17,43`), so role changes are impossible from the UI even for the owner.
- Role choices `owner | admin | member` (`AddMemberDialog.tsx:32,129`; `services/api/tenants/members.ts:23,69-75`); owner-only rules treat `admin` like `member`.
- Remove dialog copy does not mention deactivation (`MembersSettings.tsx:218-230`).

## Impact
Members click "Transfer ownership" or "Suspend", pass a step-up prompt (UIX-002), then get "You do not have permission". Root IT cannot fix the root's display name. After a rename the operator is on a dead host with no hint.

## Recommended fix
1. Know the viewer's role: read it from the members list (`user.user_id === account.user_id`) or, better, have `GET /account` return `tenant_role` (`owner|admin|member`) and `is_root_tenant`. Prefer the backend field (one source of truth).
2. Gate actions: owner or root IT → rename, status, role change, transfer; member → display name and description only. Root tenant → no status actions, no delete, slug read-only.
3. Tenant edit: send only changed fields; never send `status` (it has its own route) and omit `name` when unchanged. This unblocks root display-name edits before MTN-022 lands.
4. Members: add "Change role" for the owner; filter transfer candidates to active members; remove dialog says "their account in this tenant is deactivated and signed out".
5. After renaming the tenant you are signed in to, show the new console URL (`tenantConsoleUrl(newSlug)`) and offer to open it; the old host stops resolving to this tenant.
6. Decide whether `admin` stays a member role (backend accepts it). If it does, explain it in the picker; if not, drop it from both sides.

Preserves: backend enforcement, controlled-mode hiding, the transfer dialog, the add-member candidate endpoint.

## Acceptance criteria
- [ ] A member sees no rename, status, role or transfer actions; the owner and root IT do.
- [ ] The root tenant row has no status or delete actions.
- [ ] Root IT can save a new display name for the root tenant.
- [ ] Renaming the current tenant ends with the new console URL shown.

## Tests to add
- `TenantActions.test.tsx`: root tenant → no status/delete items.
- `TenantAddOrUpdateForm.test.tsx`: unchanged name is not sent; status is never sent on edit.
- `MembersSettings.test.tsx`: viewer = member hides transfer/role; viewer = owner shows them.

## Related
TEN-003, TEN-005, MTN-004, MTN-007, MTN-009, MTN-011, MTN-022, UIX-009, UIX-099.

## Fix 2026-12-04
- Viewer role: `useMemberPermissions(tenantId)` (in `hooks/useTenantMembers.ts`) reads the caller's own role from the role-filtered member list (`role=owner`, `role=admin`) against `account.user_id`; root IT = the root tenant's console. Chosen over a new `/account` field to avoid wiring tenant membership into the `user` package; the member list is the backend's own source.
- Rules mirrored from `service_member.go`: add / invite / remove → owner, admin or root IT (`managesMembers`); change role and transfer → owner or root IT; owner assigned directly → root IT only (`authorizeAddMember`); root-IT reassignment needs `reason` (MTN-007); transfer only to an active member; the root tenant's owner cannot be transferred.
- New: "Update Role" (admin/member) for the owner; "Invite" (email + role) on `POST /tenants/{id}/members/invites`; the transfer dialog asks root IT for a reason; the remove dialog says the account is deactivated and signed out. `admin` stays a role (the backend lets admins manage members) and the picker explains it.
- Tenants: the root tenant shows no status or delete actions in the listing or header, but its Edit stays so root IT can change the display name (MTN-022 has landed on the backend: the unchanged reserved name is accepted, so the form's payload needs no change). Delete sends `confirm_name` (the backend now requires it) and the type-to-confirm box asks for the tenant's `name`, not its display name. A rename's success message gives the new console URL from the response.
- Not changed: tenant create still sends `status` (the backend ignores it).
- Tests: `pages/settings/components/MembersSettings.test.tsx` (member sees no actions; owner sees role/transfer/remove; root tenant owner not transferable), `hooks/useTenantMembers.test.tsx` (owner, admin, member, root IT), `pages/tenants/components/TenantActions.test.tsx` (root tenant has no status/delete; delete sends `confirm_name`).
