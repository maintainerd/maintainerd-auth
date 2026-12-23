# UIX-247: A sign-in password over 128 characters answers "Validation failed" with no reason

| Field | Value |
|---|---|
| Status | ⬜ Todo |
| Type | Bug |
| Severity | Low |
| Confidence | Confirmed (reproduced by Playwright, see Evidence) |
| Mode | Both |
| Component | `web/identity/src/lib/validations/authSchema.ts:65-69` (login password: required only), `web/identity/src/pages/login/components/LoginForm.tsx` (error handling) |
| Standard | An error shown to the user states the reason (docs/qa/README.md cases D and G) |
| Found | QA run 2026-12-23, identity Sign-in / Registration / Password reset / Logout lane |

## Summary
The login schema checks only that a password is present. The server limits it to 128 characters and answers 400 `{"error":"Validation failed","details":{"password":"Password must not exceed 128 characters"}}`. The form prints only "Validation failed".

## Evidence
- Case I-LGN-10: 128 characters → 401 "invalid credentials"; 129 characters → 400, alert text "Validation failed".

## Impact / failure scenario
A person who pastes a long passphrase is told nothing about why, and cannot tell it from a server fault.

## Recommended fix
Add `max(128)` to the login password with a message, and show the first `details` value when the 400 reaches the form.

## Acceptance criteria
- [ ] A password of 129 characters is refused on the form (or the server reason is shown) with the limit in the text.
- [ ] Case I-LGN-10 passes without `knownBug`.

## Tests to add
- Remove `knownBug('UIX-247', …)` from I-LGN-10 in `web/e2e/tests/identity/sign-in/password.spec.ts`.
