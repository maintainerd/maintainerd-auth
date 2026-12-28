# UIX-336: Sign-in asks for a verification code that was never sent

| Field | Value |
|---|---|
| Status | ✅ Done |
| Type | Bug |
| Severity | High |
| Confidence | Confirmed (hands-on test of v0.2.0 on an empty database, 2026-12-27) |
| Mode | Both |
| Component | `LoginForm`, `VerifyEmailPage` |

## Summary
A user made by an admin has an unverified email. Signing in showed "Enter the code sent to …", but no code had been sent. With a username the page did not know the address at all, and the app the person came from was forgotten.

## Acceptance criteria
- [x] The code is sent when sign-in asks for it.
- [x] After a sign-in with a username the page asks for the address.
- [x] Verifying keeps the app's request.
