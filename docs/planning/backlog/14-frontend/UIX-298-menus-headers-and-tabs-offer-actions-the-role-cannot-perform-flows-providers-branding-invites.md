# UIX-298: Registration flow, identity provider, branding and invitation controls are offered to roles that cannot use them

| Field | Value |
|---|---|
| Status | ⬜ Todo |
| Type | Bug |
| Severity | Medium |
| Confidence | Confirmed (reproduced by Playwright, case C-REG-111, C-IDP-111, C-BRD-81, C-INV-81) |
| Mode | Both |
| Component | `web/console/src/pages/registration-flows/components/RegistrationFlowActions.tsx`, `…/registration-flows/details/*` (Edit, Open actions, Assign Role, Remove Role), `web/console/src/pages/identity-providers/components/IdentityProviderActions.tsx`, `…/identity-providers/details/*` (Edit, Open actions, Connect a client, Disconnect), `web/console/src/pages/branding/templates/components/BrandingActions.tsx`, `…/details/components/BrandingHeader.tsx`, the Invitations tab of `UserManagementPage` |
| Standard | A control is offered only to a role that can perform it (docs/qa/README.md, case H). Same class as UIX-217 and UIX-233 |
| Found | QA run 2026-12-23 (`docs/qa/reports/2026-12-23-b/`, console Identity providers, Registration flows, Invites and Branding lane) |

## Summary
UIX-217 and UIX-233 gated the user, role and client menus on the caller's permissions. The same gating is missing on four more areas: a role that holds only `registration-flow:read`, `idp:read` or `branding:read` sees Edit, Activate/Deactivate, Delete, Assign Role, Connect and Restore, and a role without `user:invite` still gets the Invitations tab. Every such click ends in a 403 toast.

## Evidence
- C-REG-111: the row menu of a flow lists Edit, Deactivate and Delete for a `registration-flow:read` admin; the details header shows Edit and Open actions; the Roles tab shows Assign Role.
- C-IDP-111: the same for providers, plus Connect a client.
- C-BRD-81: the details header of a template shows Edit and Open actions (activate, restore, delete) to a `branding:read` admin.
- C-INV-81: `/user-management` shows the Invitations tab to an admin without `user:invite`.
- The server answers 403 to every one of those requests (C-REG-112, C-IDP-112, C-BRD-82, C-INV-80), so this is a UI defect only.

## Impact / failure scenario
A read-only operator is shown controls that cannot work, and learns it from an error toast.

## Recommended fix
Wrap each control in the `useCanAccess`/`can(permission)` gate the user and role menus use (`registration-flow:update|delete`, `idp:update|delete|create`, `client:identity_provider:create|delete`, `branding:update|activate|delete`, `user:invite` for the tab).

## Acceptance criteria
- [ ] A read-only role sees no write control in these four areas, in menus, headers and tabs.
- [ ] Cases C-REG-111, C-IDP-111, C-BRD-81 and C-INV-81 pass without `knownBug`.

## Tests to add
- Console: gating tests per component. Remove the four `knownBug('UIX-298', …)` lines.
