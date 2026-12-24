# UIX-268: Add Member keeps offering users who are already members of the tenant

| Field | Value |
|---|---|
| Status | ✅ Done |
| Type | Bug |
| Severity | Low |
| Confidence | Confirmed (reproduced by Playwright, case C-TEN-62) |
| Mode | Both |
| Component | `web/console/src/pages/tenants/details/members/AddMemberDialog.tsx:93-104` (hides candidates whose `user_id` is in the members list) |
| Standard | A picker does not offer what is already chosen |
| Found | QA run 2026-12-23 (`docs/qa/reports/2026-12-23-a/`, console Setup, Tenants, Tenant settings and Dashboard areas) |

## Summary
Adding a pool user to a tenant gives the tenant its own copy of the account, so the member row's `user.user_id` is not the candidate's `user_id`. The dialog hides existing members by comparing those two ids, which never match, so a user who is already a member is offered again.

## Evidence
- Case C-TEN-62: add a user, open Add Member again, narrow to that user: the user is listed with a checkbox instead of "All active users have already been added as members".
- Case C-TEN-89: choosing them anyway is answered 409 by the API ("user is already a member of this tenant").

## Impact / failure scenario
An operator re-adds a member and meets a 409 toast they cannot act on.

## Recommended fix
Hide existing members by something both rows share (email or username), or have `/users/membership-candidates` exclude the tenant's members itself.

## Acceptance criteria
- [ ] A user who is already a member is not offered in Add Member.
- [ ] Case C-TEN-62 passes without `knownBug`.

## Tests to add
- Console: `AddMemberDialog.test.tsx` with a member whose copy has another id. Remove the `knownBug('UIX-268', …)` line from C-TEN-62 in `web/e2e/tests/console/tenants/members.spec.ts`.

## Fix
`AddMemberDialog` hides a candidate whose email or username (case-insensitive) matches a member's, since a member row is the tenant's own copy with another user_id. Vitest: `AddMemberDialog.test.tsx`; the marker is removed from C-TEN-62.
