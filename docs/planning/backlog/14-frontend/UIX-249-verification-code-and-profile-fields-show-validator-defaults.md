# UIX-249: The email-verification code field accepts any text and the profile step shows the validator's default English with raw field names

| Field | Value |
|---|---|
| Status | ⬜ Todo |
| Type | Bug |
| Severity | Low |
| Confidence | Confirmed (reproduced by Playwright, see Evidence) |
| Mode | Both |
| Component | `web/identity/src/pages/register/verify-email/VerifyEmailPage.tsx:22` (`.min(6).max(6)` without messages), `web/identity/src/pages/register/profile/components/RegisterProfileForm.tsx:18-19` (`.min(1).max(100)`, no trim) |
| Standard | Messages are sentences from the catalog (docs/qa/README.md cases C, D and L) |
| Found | QA run 2026-12-23, identity Sign-in / Registration / Password reset / Logout lane |

## Summary
The verification code field does not strip non-digits or cap its length (unlike the SMS and MFA fields), and its errors are yup's defaults: "code must be at least 6 characters", "code must be at most 6 characters". The profile step shows "last_name must be at most 100 characters" (raw field name, not translated) and accepts a whitespace-only first name.

## Evidence
- Case I-SGN-32: typing `12ab3456789` leaves the value as typed; five digits → "code must be at least 6 characters".
- Case I-SGN-66: last name of 101 characters → "last_name must be at most 100 characters"; first name `   ` is not refused.

## Impact / failure scenario
Untranslated, developer-facing text in a user flow; a blank first name can be saved.

## Recommended fix
Give each rule a catalog message, set `inputMode="numeric"` with a digits-only filter and `maxLength=6` on the code field, and `trim()` the profile names.

## Acceptance criteria
- [ ] The code field takes six digits only; every error is a catalog sentence.
- [ ] A blank first name is refused. Cases I-SGN-32 and I-SGN-66 pass without `knownBug`.

## Tests to add
- Remove `knownBug('UIX-249', …)` from I-SGN-32 and I-SGN-66 in `web/e2e/tests/identity/registration/`.
