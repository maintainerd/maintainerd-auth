# MTN-024: A member made "Admin" gets an empty console

| Field | Value |
|---|---|
| Status | ✅ Done |
| Type | Gap |
| Severity | Medium |
| Confidence | Confirmed (hands-on test, 2026-12-28) |
| Mode | Both |
| Component | `internal/tenant` membership, tenant members page |

## Summary
MTN-006 defined "admin" as the role that manages members. Managing members also needs `tenant:update`, which the role did not bring. So somebody invited or promoted as Admin saw the dashboard and "You don't have access" everywhere, while the dialog promised "Admins can add and remove members".

## Decision
An admin administers the tenant: the membership brings the tenant's `super-admin` role, as ownership does, and loses it on demotion and removal. This is what "Admin" means in Auth0 (tenant members), Clerk (`org:admin`), Okta and GitHub organizations. The owner keeps for themselves: renaming and deleting the tenant, member roles, the transfer, and their own account.

Because the role is now worth having, only the owner makes admins, or root IT from the root console for another tenant. Inside the root tenant every caller with `tenant:update` counts as root IT, so there it is the owner alone; otherwise a limited operator could lift an accomplice above themselves.

Admins from before this change keep what they had: nothing is granted at an upgrade. The owner sets them to Member and back to Admin to give them the role.

## Acceptance criteria
- [x] Adding, inviting (on acceptance) and promoting an admin grants `super-admin`; demoting and removing takes it back; caches are dropped.
- [x] An admin adds and invites members, not admins; the console offers only what the caller may give.
- [x] By hand: an admin cannot remove, demote, disable or delete the owner, set their password, make himself owner, rename or delete the tenant.
