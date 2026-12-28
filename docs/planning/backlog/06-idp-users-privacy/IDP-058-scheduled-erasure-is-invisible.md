# IDP-058: An erasure an administrator scheduled was invisible and could not be taken back

| Field | Value |
|---|---|
| Status | ✅ Done |
| Type | Bug |
| Severity | High |
| Confidence | Confirmed (hands-on test, 2026-12-28) |
| Mode | Both |
| Component | internal/user, web/console/src/pages/users |

## What happened
**Erase User Data** schedules an irreversible erasure in 30 days. After that the user's page looked exactly as before: no date, no hint, and no way to stop it, neither in the console nor in the API. An erasure scheduled for the wrong person ran without anybody seeing it again. (A deletion the user asks for has had its notice and its cancel button all along.)

## Fix
`GET` and `DELETE /users/{id}/erasure-requests` read and cancel it. Reading needs `user:read`; cancelling needs `user:update` and a fresh second factor, like cancelling a self-service deletion, which stays separate because it also re-enables the account. The user's page shows the date and **Cancel erasure** until it starts. The cancel is in the audit log.

## Proof
`TestDataErasureService_SeeAndCancel`, `TestDataErasureHandler_SeeAndCancel`, `UserDeletionNotice.test.tsx`; by hand.
