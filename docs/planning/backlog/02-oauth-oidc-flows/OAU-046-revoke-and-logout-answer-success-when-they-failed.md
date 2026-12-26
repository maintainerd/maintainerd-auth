# OAU-046: Revoke, logout and "sign out everywhere" answer success when they failed

| Field | Value |
|---|---|
| Status | ✅ Done |
| Type | Bug · Security |
| Severity | Medium |
| Confidence | Confirmed (test against a real database with a table taken away) |
| Mode | Both |
| Component | `internal/oauth/service_token.go`, `internal/oauth/service_session.go`, `internal/authn/service_session.go`, `internal/user/service_user_role.go` |

## Summary
Writes that end access ignored their error (`_, _ = repo.Revoke…`), so the caller was told it was done:
- `POST /oauth/revoke` answered 200 and logged "Refresh token revoked" while the token still worked.
- `/oauth/end_session` cleared the cookies and showed the signed-out page while the session was still live. The log said so ("the browser stays signed in"); the user was not told. Back-channel logout answered 200.
- "Sign out everywhere" ignored a failure to revoke refresh tokens. The comment said the session rows are the primary control, but a device or CIBA sign-in has no session row, so that device stayed signed in.
- A stolen refresh token whose family could not be revoked, and a role change that could not end the user's sessions, left no trace.

## Acceptance criteria
- [x] Revoke, logout (both kinds) and "sign out everywhere" answer an error when they did not do it, and can be tried again.
- [x] No success event is recorded for a logout that failed, and the browser keeps its cookies.
- [x] A failed family revoke and a failed sign-out after a role change are logged as errors.

## Fix 2026-12-26
- A refresh token revoked by another request in the meantime still answers 200.
- Ending one session stays best effort for its refresh tokens: they are refused once the session is over.
- Not changed: a back-channel logout token is single-use, so the retry needs a new one.

**Tests:** `TestOutage_RevokeAndLogoutSayTheyFailed` (integration), `TestRevoke_FailureIsNotA200`, `TestLogout_FailureIsNotSignedOut`. Two unit tests had the old answer written down and were corrected.
