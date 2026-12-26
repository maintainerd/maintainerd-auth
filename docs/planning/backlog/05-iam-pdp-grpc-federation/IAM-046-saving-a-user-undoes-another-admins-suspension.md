# IAM-046: Saving a user undoes another admin's suspension

| Field | Value |
|---|---|
| Status | ✅ Done |
| Type | Bug · Security |
| Severity | Medium |
| Confidence | Confirmed (production-mode server, identical requests sent at the same moment) |
| Mode | Both |
| Component | `internal/user/service_user.go`, `web/console/src/pages/users/form/UserAddOrUpdateForm.tsx` |

## Summary
`PUT /users/{id}` required a status, and the console sent back the one it had loaded. Admin A suspends a user while admin B has the edit form open; B saves a new phone number, and the user is active again. Nobody is told.

Over gRPC, `UpdateUser` without a status wrote an empty one, which the database refuses.

## Acceptance criteria
- [x] The status may be left out of an edit, and then stays as stored; the user's sessions are not touched either.
- [x] The console sends the status only when the admin changed it.

## Fix 2026-12-26
- 15 rounds of a suspension and three edits at the same moment: the user stayed suspended each time. Before, 10 of 15 ended active.
- Tests: `TestUserEdit_KeepsTheStatusItDoesNotName` (integration), `UserAddOrUpdateForm.test.tsx`.
- Reference: Auth0 and Okta update users with partial requests, so a field that is not sent is not changed.
