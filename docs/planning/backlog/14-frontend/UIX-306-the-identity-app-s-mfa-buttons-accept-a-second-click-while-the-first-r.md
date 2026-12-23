# UIX-306: The identity app's MFA buttons accept a second click while the first request is in flight

| Field | Value |
|---|---|
| Status | ⬜ Todo |
| Type | Bug |
| Severity | Medium |
| Confidence | Confirmed (reproduced by Playwright, cases I-MFA-06, I-MFA-26, I-MFA-32, I-MFA-33, I-MFA-34, I-MFA-36, I-MFA-49, I-MFA-51, I-MFA-52, I-MFA-53 and I-MFA-54) |
| Mode | Both |
| Component | `web/identity/src/pages/account/mfa/` (`TOTPSetupPage.tsx`, `SMSSetupPage.tsx`, `EmailOtpSetupPage.tsx`, `PasskeySetupPage.tsx`, `MFAPage.tsx`, `MfaShell.tsx` `ConfirmRemoveDialog`) and `web/identity/src/components/stepup/StepUpDialog.tsx` |
| Standard | Exactly-once submission of state-changing actions (UIX-219, UIX-226 for the console) |
| Found | QA run 2026-12-23, identity MFA lane |

## Summary
Every MFA button relies on the mutation's `isPending` re-rendering it as `disabled`. A fast double click lands the second click before that render, so the handler runs twice. The console fixed the same class with `useSubmitOnce` (UIX-219, UIX-226); the identity app has no such guard (`grep useSubmitOnce web/identity` finds nothing).

## Evidence
`expectExactlyOneWrite` after one `dblclick`:
- Begin setup: `["POST /api/v1/mfa/totp/enroll", "POST /api/v1/mfa/totp/enroll"]` (I-MFA-06).
- Verify & enable (TOTP, SMS, email), Regenerate, Remove (TOTP, SMS, email), Reset MFA, Register passkey, Send verification code (SMS, email) and the step-up dialog's Verify each send two requests (I-MFA-32, -33, -34, -36, -26, -49, -51, -52, -53, -54).

## Impact / failure scenario
- A second `totp/enroll` replaces the pending secret: the page shows the secret of whichever response lands last, which may not be the one the server kept, so the code the person types is refused.
- A second `backup-codes/regenerate` mints a second set of codes and invalidates the first one the person is already reading.
- A second `DELETE` answers 404 after the success toast and may be shown as an error; a second `sms/enroll` sends two texts (SMS cost, and it spends the per-number throttle).
- Each duplicate is audited twice.

## Recommended fix
Port `useSubmitOnce` to the identity app and wrap the handler of each button above, so a ref set synchronously ignores a second call until the first settles. The sibling account pages (profiles, security, sessions, devices, deletion) need the same guard; fix them in one change.

## Acceptance criteria
- [ ] One double click on each button above sends one request.
- [ ] The cases listed under Confidence pass without `knownBug`.

## Tests to add
- Identity: a unit test for the hook that fires two clicks before the mutation resolves and asserts one call.
- Remove the `knownBug('UIX-306', …)` lines from `web/e2e/tests/identity/mfa/`.

## Also found
Same class on the other identity pages, found by the other lanes: Sign out other devices, the Sign out everywhere confirm and Cancel the deletion (I-SES-19, I-SES-21, I-DEL-20); delete-profile confirm, Send code and Send password reset link (I-ACC-25, I-ACC-27); Save preferences, consent Withdraw and Disconnect (I-ACC-87, I-ACC-131, I-ACC-106). Fix them in the same change.
