# AUN-034: A second factor the tenant forbids locks its owner out of every important action

| Field | Value |
|---|---|
| Status | ✅ Done |
| Type | Bug |
| Severity | High |
| Confidence | Confirmed (hands-on test with the owner of a second tenant, 2026-12-28) |
| Mode | Both |
| Component | `internal/mfa` step-up gates, `RegisterInvite` |

## Summary
Accepting an invitation enrolled "code by email" for the new account, whether or not the tenant allows that method. A new tenant does not. So the first owner of every new tenant was asked for a second factor before any important action, was told "No second factor is available, set one up", and setting one up asked for a second factor again. Only an administrator's reset helps, and the first owner has no other administrator.

The same dead end met everybody whose only method the tenant later switched off.

Seen beside it: at sign-in, a phone, email or backup-code lookup that failed counted as "has no such factor", so a database error skipped the second step for people who only have those. And a failed insert of the email factor was ignored inside a transaction it had already broken.

## Decision
A factor counts for the step-up gates only when the tenant permits it. This is how Okta, Auth0 and Keycloak treat it: a person whose methods are no longer permitted is asked to enroll one that is.

## Acceptance criteria
- [x] An invitation enrolls the email factor only where email codes are allowed.
- [x] With only forbidden factors, a permitted one can be enrolled without a step-up, as for an account that has none; with one permitted factor or a usable backup code the step-up stays.
- [x] A factor that cannot be read refuses the sign-in and the gate; it is never read as "none".
- [x] The invited owner sets up an authenticator app and then confirms an important action with it (done by hand).
