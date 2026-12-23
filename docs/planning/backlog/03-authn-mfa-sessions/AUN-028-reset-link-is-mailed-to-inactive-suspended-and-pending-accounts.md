# AUN-028: Forgot-password mails a reset link to inactive, suspended and pending accounts

| Field | Value |
|---|---|
| Status | ✅ Done |
| Type | Bug |
| Severity | Medium |
| Confidence | Confirmed (reproduced by Playwright, see Evidence) |
| Mode | Both |
| Component | `internal/authn/service_forgot_password.go:~125` (the `user.Status != shared.StatusActive` guard), `POST /forgot-password` |
| Standard | A deactivated account receives no credential mail (docs/qa/README.md case H) |
| Found | QA run 2026-12-23, identity Sign-in / Registration / Password reset / Logout lane |

## Summary
The service says it skips accounts that are not active ("Don't reveal if user is inactive for security"), but a user whose status is `inactive`, `suspended` or `pending` is mailed a "Password Reset Request" with a working link, the same as an active one.

## Evidence
- Case I-PWR-08: three users set to inactive, suspended and pending (admin PATCH status); `POST /forgot-password` for each answers the same 200 as for an active user, and each mailbox holds a reset link.

## Impact / failure scenario
A suspended or deactivated person keeps receiving credential mail, and the guard that was meant to keep the answer identical hides nothing because the mail is sent anyway. After a reset the account is still refused at sign-in, so the exposure is limited to the mail and the reset of a password the admin meant to freeze.

## Recommended fix
Find why the status check does not apply (the lookup may return a status in another casing or a different type) and add an integration test that asks for a reset for every status.

## Acceptance criteria
- [ ] Only an active account is mailed a link; every status gets the same HTTP answer and timing.
- [ ] Case I-PWR-08 passes without `knownBug`.

## Tests to add
- Remove `knownBug('AUN-028', …)` from I-PWR-08 in `web/e2e/tests/identity/password-reset/forgot.spec.ts`.

## Fix 2026-12-23
- The inactive-status guard returned early but left `user` set, so the mail below went out anyway. It now clears `user`, so only an active account is mailed and every status answers like an unknown address.
- Tests: `TestForgotPasswordService_SendPasswordResetEmail_NotActiveSendsNothing` (inactive, suspended, pending; failed before the fix). I-PWR-08 no longer carries `knownBug`.
