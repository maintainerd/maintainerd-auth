# TEN-031: The console cannot invite the first owner of a new tenant

| Field | Value |
|---|---|
| Status | ✅ Done |
| Type | Bug |
| Severity | High |
| Confidence | Confirmed (hands-on test with a second tenant, 2026-12-28) |
| Mode | Both |
| Component | Tenant members page, `GET /tenants/{id}/members` |

## Summary
A new tenant waits for its first owner, who "accepts the invitation" according to the guide. The Invite dialog offered "Member" and "Admin" only, and said that ownership moves by transfer, which needs an owner. The tenant stayed pending, unless somebody found that "Add Member" offers "Owner" for people of the first tenant. The API could do it all along (MTN-006).

Once invited, the owner opened the link and read "Sign-in is unavailable": the page first asks whether there is a session, and that question was refused for a pending tenant.

Beside it: the search on the members page looked at the ten members in view, so a member on another page was "not found".

## Acceptance criteria
- [x] For a tenant without an owner, root IT's Invite dialog starts with "Owner" and says that the tenant becomes active with it. The empty list says the same.
- [x] The invited owner sees the sign-up form, and the tenant is active after it.
- [x] The search asks the server and finds a username, email or name on any page.
