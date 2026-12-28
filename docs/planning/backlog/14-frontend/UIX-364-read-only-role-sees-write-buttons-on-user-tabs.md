# UIX-364: A read-only role sees write buttons on the tabs of a user

| Field | Value |
|---|---|
| Status | ✅ Done |
| Type | Bug |
| Severity | Medium |
| Confidence | Confirmed (hands-on test, 2026-12-28) |
| Mode | Both |
| Component | `web/platform/src/pages/users/details`, `web/platform/src/pages/webhooks` |

## Summary
A role with `:read` permissions only still saw Add Role, Add Profile, Revoke, Disconnect, Forget device, Reset MFA and Replay. The server refused each one, so nothing could be changed, but the person was offered actions that can only fail. The settings page also showed an error message, because it asked for the member list, which only members may read.

## Fix
Each action asks `useCan` for the permission of its endpoint: `user:update` on the user tabs, `user:mfa:reset` for Reset MFA (it has its own permission), `webhook-endpoint:update` for Replay. The member list fails quietly for people who are not members.

## Proof
`readOnlyTabs.test.tsx`, `UserHeader.test.tsx`; by hand as a viewer: every tab of 12 records.
