# TEN-032: "Add Member" says that everybody is a member already

| Field | Value |
|---|---|
| Status | ✅ Done |
| Type | Bug |
| Severity | Medium |
| Confidence | Confirmed (hands-on test as the owner of a second tenant, 2026-12-28) |
| Mode | Both |
| Component | `AddMemberDialog` |

## Summary
In a tenant's own console the dialog asked for the root tenant's operators, a list only root IT may read. The refusal was shown as "All active users have already been added as members". The API lets the owner add the tenant's own users (MTN-006); the console had no way to.

Beside it: a search without a hit said the same; the role could only be chosen while the tenant had no owner; members without a name were blank in the transfer dialog; and removing a member advised "Add them again to restore access", which does not work because the account is deactivated.

## Acceptance criteria
- [x] The dialog lists the tenant's own active users there, and the operators in the root console.
- [x] No hit, a failed load and "all added" are three different messages.
- [x] The removal text names the steps that work: activate the account, then add it. Done by hand.
